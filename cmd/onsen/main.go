// onsen manages an Onsen machine: Omarchy Quattro plus the commits in this
// fork. Install it from the fork's checkout:
//
//	go install ./cmd/onsen
//
// After that, onsen update keeps it current with the fork on its own.
package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"os/user"
	"strings"
	"syscall"
	"time"
	"unicode"
	"unicode/utf8"
	"unsafe"

	"github.com/spf13/cobra"

	"github.com/lkingland/onsen/internal/run"
	"github.com/lkingland/onsen/internal/update"
)

// system is the runner for the real machine, shared with the signal
// handler.
var system = run.System()

func main() {
	// Ctrl-C or SIGTERM stops the run once the program running now has
	// finished, cleanly or not; onsen itself does not die mid-program.
	ctx, cancel := context.WithCancel(context.Background())
	sigs := make(chan os.Signal, 1)
	signal.Notify(sigs, os.Interrupt, syscall.SIGTERM)
	go func() {
		for sig := range sigs {
			cancel()
			if sig == syscall.SIGTERM {
				system.Signal(sig)
			}
		}
	}()
	code := execute(ctx, os.Args[1:], os.Stdout, os.Stderr)
	signal.Stop(sigs)
	cancel()
	os.Exit(code)
}

// execute runs onsen with args and returns its exit status.
func execute(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	root := rootCmd(stdout)
	root.SetArgs(args)
	root.SetOut(stdout)
	root.SetErr(stderr)
	err := root.ExecuteContext(ctx)
	var code update.ExitCode
	switch {
	case err == nil:
		return 0
	case errors.As(err, &code):
		return int(code)
	default:
		fmt.Fprintln(stderr, "==> "+sentence(err.Error()))
		return 1
	}
}

// sentence is msg as onsen prints it: a capital first letter and a full stop.
func sentence(msg string) string {
	r, n := utf8.DecodeRuneInString(msg)
	msg = string(unicode.ToUpper(r)) + msg[n:]
	if !strings.HasSuffix(msg, ".") {
		msg += "."
	}
	return msg
}

func rootCmd(stdout io.Writer) *cobra.Command {
	root := &cobra.Command{
		Use:   "onsen",
		Short: "Manage this Onsen machine",
		Long: `onsen manages an Onsen machine: Omarchy Quattro plus the commits in the
Onsen fork.

With no command it shows the machine's status.`,
		Args:          cobra.NoArgs,
		SilenceUsage:  true,
		SilenceErrors: true,
		RunE: func(cmd *cobra.Command, _ []string) error {
			fmt.Fprintln(stdout, "onsen: the machine's status is not shown yet.")
			fmt.Fprintln(stdout, "  onsen update --check   check this machine against the edition")
			fmt.Fprintln(stdout, "  onsen update           bring it fully up to date")
			fmt.Fprintln(stdout, "  onsen identity         compare the machine's identity files with their copies")
			fmt.Fprintln(stdout, "  onsen compose          show what this machine's layers make of the fork")
			fmt.Fprintln(stdout, "  onsen host new <name>  make a new machine's host file, on the lead")
			return nil
		},
	}
	root.AddCommand(updateCmd(stdout))
	root.AddCommand(identityCmd(stdout))
	root.AddCommand(diffCmd(stdout))
	root.AddCommand(composeCmd(stdout))
	root.AddCommand(hostCmd(stdout))
	return root
}

// defaults is the configuration for this machine, from flags.
func defaults(fork, pkgbuilds, host string) (update.Config, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return update.Config{}, err
	}
	me, err := user.Current()
	if err != nil {
		return update.Config{}, err
	}
	cfg := update.Defaults(home, me.Username)
	if fork != "" {
		cfg.Fork = fork
	}
	if pkgbuilds != "" {
		cfg.PKGBUILDs = pkgbuilds
	}
	cfg.Host = host
	return cfg, nil
}

func identityCmd(stdout io.Writer) *cobra.Command {
	var capture bool
	var fork, host string
	cmd := &cobra.Command{
		Use:   "identity",
		Short: "Compare the machine's identity files with their copies",
		Long: `Compare the files that make this machine itself (the tailnet node key,
the SSH host keys, the Syncthing device, the Bluetooth pairings, the
touch-to-sudo enrolment) with their copies under ~/state/identity/<host>,
and list each that differs or is on one side only. Copies still directly
under ~/state/identity, from before each host had a directory, are named
with where the next update moves them, if they are this machine's.

onsen update keeps the two in step on every run, with the live file
winning. --capture does the live-to-copy half now, for a backup before a
rebuild; it refuses a --host that is not this machine.`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			cfg, err := defaults(fork, "", host)
			if err != nil {
				return err
			}
			u := &update.Updater{Config: cfg, Run: system, Out: stdout, Err: cmd.ErrOrStderr()}
			return u.CompareIdentity(cmd.Context(), capture)
		},
	}
	cmd.Flags().BoolVar(&capture, "capture", false, "refresh the copies from the live files")
	cmd.Flags().StringVar(&host, hostFlag, "", hostUsage)
	cmd.Flags().StringVar(&fork, "fork", "", "the fork's checkout (default ~/src/kingland.io/onsen)")
	return cmd
}

func diffCmd(stdout io.Writer) *cobra.Command {
	var ignoredOnly, names bool
	var host string
	cmd := &cobra.Command{
		Use:   "diff",
		Short: "Show how the live config differs from what the edition ships",
		Long: `Show, as unified diffs, every file the edition ships into ~/.config,
~/.gnupg, and ~/.ssh whose live copy differs from the edition's, and name
every local file below a path on the drift-ignore lists
(default/onsen/drift-ignore and the machine's layers').

The drift check (onsen update --check) stops on a managed file that was
edited, but never looks at an ignored one: those are files an app rewrites
itself, so they drift silently and are lost at a rebuild. This shows that
drift too, so a change worth keeping can be carried into the fork by hand.`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			cfg, err := defaults("", "", host)
			if err != nil {
				return err
			}
			u := &update.Updater{Config: cfg, Run: system, Out: stdout, Err: cmd.ErrOrStderr()}
			entries, err := u.Diff(cmd.Context())
			if err != nil {
				return err
			}
			shown := 0
			for _, e := range entries {
				if ignoredOnly && !e.Ignored {
					continue
				}
				shown++
				var kind string
				switch {
				case e.Skel == "":
					kind = "local, under an ignored path; the edition ships nothing here"
				case e.Live == "":
					kind = "missing; the edition ships it"
				case e.Ignored:
					kind = "ignored; its app rewrites it, so onsen update never stops on it"
				default:
					kind = "managed; onsen update stops on it until the fork carries or reverts it"
				}
				fmt.Fprintf(stdout, "==> ~/%s (%s)\n", e.Rel, kind)
				if names || e.Skel == "" || e.Live == "" {
					continue
				}
				c := exec.CommandContext(cmd.Context(), "diff", "-u", "--label", "edition/"+e.Rel, "--label", "live/"+e.Rel, e.Skel, e.Live)
				c.Stdout = stdout
				c.Stderr = cmd.ErrOrStderr()
				if err := c.Run(); err != nil {
					var exit *exec.ExitError
					if !errors.As(err, &exit) || exit.ExitCode() > 1 {
						return fmt.Errorf("diff ~/%s: %w", e.Rel, err)
					}
				}
			}
			if shown == 0 {
				fmt.Fprintln(stdout, "The live config is as the edition ships it.")
			}
			return nil
		},
	}
	cmd.Flags().BoolVar(&ignoredOnly, "ignored", false, "only the files drift-ignore covers")
	cmd.Flags().BoolVar(&names, "names", false, "name the files without the diffs")
	cmd.Flags().StringVar(&host, hostFlag, "", hostUsage)
	return cmd
}

func composeCmd(stdout io.Writer) *cobra.Command {
	var fork, host string
	var o update.ComposeOptions
	cmd := &cobra.Command{
		Use:   "compose",
		Short: "Show what a machine's layers make of the fork",
		Long: `Show a machine's composition of the fork: its host, its platform, its
layers in order (the base, onsen/platforms/<platform>, each feature its
host switches on, onsen/hosts/<host>), the declared packages, removals,
services and drift-ignore lines it adds up to, and every path where a
layer replaces an earlier one's file. Each section is sorted, one per
line, so two runs diff cleanly.

--out writes the composed tree instead, into a directory that must be
absent or empty: the commit's tree with each layer's tree/ copied over it,
and no layer directories, as the packages are built from it.

With --commit everything is read from that commit (the host file, the
lists, the trees), never from the working copy. --out without --commit
writes the bookmark's. compose changes nothing else, and needs neither
sudo nor the card.`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			cfg, err := defaults(fork, "", host)
			if err != nil {
				return err
			}
			u := &update.Updater{Config: cfg, Run: system, Out: stdout, Err: cmd.ErrOrStderr()}
			return u.Compose(cmd.Context(), o)
		},
	}
	cmd.Flags().StringVar(&host, hostFlag, "", hostUsage)
	cmd.Flags().StringVar(&o.Platform, "platform", "", "compose for this platform (default: omarchy-hw-platform's answer)")
	cmd.Flags().StringVar(&o.Commit, "commit", "", "read this commit, not the working copy")
	cmd.Flags().StringVar(&o.Out, "out", "", "write the composed tree into this directory (absent or empty)")
	cmd.Flags().StringVar(&fork, "fork", "", "the fork's checkout (default ~/src/kingland.io/onsen)")
	return cmd
}

func hostCmd(stdout io.Writer) *cobra.Command {
	host := &cobra.Command{Use: "host", Short: "Manage the machines in the fork", Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error { return cmd.Help() }}
	var fork string
	var o update.NewHostOptions
	cmd := &cobra.Command{
		Use:   "new <name>",
		Short: "Make a new machine's host file, on the lead",
		Long: `Make onsen/hosts/<name>/host in the fork, before the machine it names has
the edition. It lists the features and asks which to switch on (--feature
answers instead), writes the file, shows what the machine will get, and
commits that one file, signed by the card. Other changes in the working
copy stay where they are.

The bookmark moves to the commit when the working copy sits directly on
it. Otherwise the commit is left where it is, and the two commands that
put it on the bookmark are shown.

It runs on the lead only, the host whose file says lead: a commit made on
any other machine has no way into the fork.`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, err := defaults(fork, "", "")
			if err != nil {
				return err
			}
			gpgTTY(0)
			o.Name, o.In = args[0], cmd.InOrStdin()
			u := &update.Updater{Config: cfg, Run: system, Out: stdout, Err: cmd.ErrOrStderr()}
			return u.NewHost(cmd.Context(), o)
		},
	}
	cmd.Flags().StringArrayVar(&o.Features, "feature", nil, "switch this feature on, without asking (repeat, in order)")
	cmd.Flags().StringVar(&o.Platform, "platform", "", "show what it gets on this platform (default: this machine's)")
	cmd.Flags().BoolVar(&o.NoCommit, "no-commit", false, "write the file and stop")
	cmd.Flags().StringVar(&fork, "fork", "", "the fork's checkout (default ~/src/kingland.io/onsen)")
	host.AddCommand(cmd)
	return host
}

// The --host flag names the machine's host in the fork (onsen/hosts/<name>)
// in place of /etc/hostname.
const (
	hostFlag  = "host"
	hostUsage = "the host in the fork to compose (default: /etc/hostname)"
)

func updateCmd(stdout io.Writer) *cobra.Command {
	var check, local bool
	var fork, pkgbuilds, host string
	cmd := &cobra.Command{
		Use:   "update",
		Short: "Bring this machine fully up to date",
		Long: `Bring this machine fully up to date from every source: the fork's own
commits, upstream Omarchy Quattro, and every package.

The machine whose host file says lead rebases the fork onto upstream,
installs the result, and pushes it to origin. Every other machine follows:
it installs exactly the commit origin has, once it is shown to be signed by
the edition's key, and neither rebases nor pushes.

  1. Drift: stop, changing nothing, if config the edition ships was edited
     by hand or a package was installed that the edition does not declare.
     (A follower's checkout has moved by then: see 2.)
  2. Rebase the fork onto upstream Quattro; a conflict stops the run, and
     so do commits on origin that this checkout does not know, and commits
     of ours that the edition's key did not sign.
     If that changed onsen itself, install onsen again and carry on as the
     new build. Show upstream's changes to every file a layer carries in
     place of the base's, any machine's. Pull upstream's PKGBUILDs and
     show what changed under pkgbuilds/omarchy-nvim, the Neovim config
     this edition carries a copy of.
     A follower does this step first, before the drift check: it looks
     at origin and moves its checkout there. Commits made in its own checkout
     stop it, unless --local says to build them.
  3. Build, sign, and publish the edition's packages to [onsen].
  4. Point pacman at [onsen] first; remove what the edition takes away.
  5. Run omarchy update unattended, then install the declared packages,
     bring the machine's identity files and their copies under
     ~/state/identity/<host> into step (onsen identity --help).
  6. Copy the edition's config into ~/.config, ~/.gnupg, and ~/.ssh, then
     enable the declared services, so a unit the config ships is in place.
  7. On the lead, if the run had no problem: scan the layers for secrets,
     check that every host file can be read,
     then push the fork to origin. A push that is refused is reported, and
     is not forced.
Last, offer the reboot the update needs, if any. sudo is asked for once,
up front, and kept fresh for the whole run.

--check runs the drift check only, reports the fork's state, and says what
a run would fetch, build and push. It moves nothing.`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			cfg, err := defaults(fork, pkgbuilds, host)
			if err != nil {
				return err
			}
			gpgTTY(0)
			u := &update.Updater{
				Config: cfg,
				Run:    system,
				Out:    stdout,
				Err:    cmd.ErrOrStderr(),
				Now:    time.Now,
				Getenv: os.Getenv,
				Local:  local,
				Self: &update.Self{
					Current: update.Source,
					Reexec: func(path string, extra ...string) error {
						return syscall.Exec(path, os.Args, append(os.Environ(), extra...))
					},
				},
			}
			return u.Update(cmd.Context(), check)
		},
	}
	cmd.Flags().BoolVar(&check, "check", false, "check for drift and report the fork's state; change nothing")
	cmd.Flags().BoolVar(&local, "local", false, "on a machine that follows, build its checkout's own commits too")
	cmd.Flags().StringVar(&fork, "fork", "", "the fork's checkout (default ~/src/kingland.io/onsen)")
	cmd.Flags().StringVar(&pkgbuilds, "pkgbuilds", "", "upstream's omarchy-pkgs checkout (default ~/src/kingland.io/omarchy-pkgs)")
	cmd.Flags().StringVar(&host, hostFlag, "", hostUsage)
	return cmd
}

// gpgTTY gives pinentry the terminal on fd when it is one: jj and makepkg
// sign with the card.
func gpgTTY(fd uintptr) {
	if os.Getenv("GPG_TTY") != "" {
		return
	}
	// A terminal, not just any character device: /dev/null is one too.
	var t syscall.Termios
	if _, _, errno := syscall.Syscall(syscall.SYS_IOCTL, fd, syscall.TCGETS, uintptr(unsafe.Pointer(&t))); errno != 0 {
		return
	}
	if tty, err := os.Readlink(fmt.Sprintf("/proc/self/fd/%d", fd)); err == nil {
		os.Setenv("GPG_TTY", tty)
	}
}
