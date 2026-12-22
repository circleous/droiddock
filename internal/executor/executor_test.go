package executor_test

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/circleous/droiddock/internal/avd"
	"github.com/circleous/droiddock/internal/config"
	"github.com/circleous/droiddock/internal/emulator"
	"github.com/circleous/droiddock/internal/environment"
	"github.com/circleous/droiddock/internal/executor"
	"github.com/circleous/droiddock/internal/session"
)

// fakePorts records every call so tests can check what reached the programs
// the executor would otherwise run.
type fakePorts struct {
	calls   []string
	name    string
	err     error
	copied  []string
	edited  []string
	launch  []any
	adbArgs [][]string
	login   bool
}

func (f *fakePorts) ports() executor.Ports {
	return executor.Ports{
		AvdName: func(tokenPath, serial string) (string, error) {
			f.calls = append(f.calls, "avd-name")
			f.adbArgs = append(f.adbArgs, []string{tokenPath, serial})
			return f.name, f.err
		},
		Stop: func(addr, tokenPath, serial string) error {
			f.calls = append(f.calls, "stop")
			f.adbArgs = append(f.adbArgs, []string{addr, tokenPath, serial})
			return f.err
		},
		Launch: func(path, name string, variant emulator.Variant, flags []string) error {
			f.calls = append(f.calls, "launch")
			f.launch = []any{path, name, variant, flags}
			return f.err
		},
		OpenEditor: func(path string) error {
			f.calls = append(f.calls, "edit")
			f.edited = append(f.edited, path)
			return f.err
		},
		Copy: func(text string) {
			f.calls = append(f.calls, "copy")
			f.copied = append(f.copied, text)
		},
		StartAtLogin: func() (bool, error) {
			f.calls = append(f.calls, "read-login")
			return f.login, f.err
		},
		SetStartAtLogin: func(on bool) error {
			f.calls = append(f.calls, "set-login")
			if f.err == nil {
				f.login = on
			}
			return f.err
		},
	}
}

func run(t *testing.T, f *fakePorts, effect session.Effect) session.Outcome {
	t.Helper()
	return executor.Executor{Ports: f.ports()}.Run(effect)
}

func writeFile(t *testing.T, path, contents string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(contents), 0o644); err != nil {
		t.Fatal(err)
	}
}

// makeAVD creates an AVD named name in home and returns its entry.
func makeAVD(t *testing.T, home, name string) avd.Entry {
	t.Helper()
	dir := filepath.Join(home, name+".avd")
	writeFile(t, filepath.Join(dir, "config.ini"), "AvdId="+name+"\n")
	ini := filepath.Join(home, name+".ini")
	writeFile(t, ini, "path="+dir+"\n")
	return avd.Entry{Name: name, INIPath: ini, Dir: dir}
}

func TestRunScanAndDeleteUseTheEffectsAVDHome(t *testing.T) {
	home := t.TempDir()
	pixel := makeAVD(t, home, "Pixel_4")
	makeAVD(t, home, "A16_Playstore")
	f := &fakePorts{}

	scanned := run(t, f, session.Effect{Kind: session.EffectScanAVDs, AVDHome: home})
	if scanned.Err != nil || len(scanned.Entries) != 2 {
		t.Fatalf("scan = %+v", scanned)
	}

	deleted := run(t, f, session.Effect{Kind: session.EffectDeleteFiles, Entry: pixel})
	if deleted.Err != nil {
		t.Fatalf("delete error = %v", deleted.Err)
	}
	rescanned := run(t, f, session.Effect{Kind: session.EffectScanAVDs, AVDHome: home})
	if len(rescanned.Entries) != 1 || rescanned.Entries[0].Name != "A16_Playstore" {
		t.Fatalf("after delete, scan = %+v", rescanned.Entries)
	}
	if len(f.calls) != 0 {
		t.Fatalf("AVD files must not go through ports: %v", f.calls)
	}
}

func TestRunOpenEditorCreatesConfigFirst(t *testing.T) {
	path := filepath.Join(t.TempDir(), "droiddock", "config.toml")
	f := &fakePorts{}

	out := run(t, f, session.Effect{Kind: session.EffectOpenEditor, ConfigPath: path})
	if out.Err != nil {
		t.Fatalf("open editor error = %v", out.Err)
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("config file not created before opening: %v", err)
	}
	if !reflect.DeepEqual(f.edited, []string{path}) {
		t.Fatalf("editor opened %v, want %s", f.edited, path)
	}

	f.err = errors.New("xdg-open failed")
	if out := run(t, f, session.Effect{Kind: session.EffectOpenEditor, ConfigPath: path}); !errors.Is(out.Err, f.err) {
		t.Fatalf("editor error = %v, want %v", out.Err, f.err)
	}
}

func TestRunOpenEditorStopsWhenConfigCannotBeCreated(t *testing.T) {
	blocker := filepath.Join(t.TempDir(), "file")
	writeFile(t, blocker, "not a directory")
	f := &fakePorts{}

	out := run(t, f, session.Effect{Kind: session.EffectOpenEditor, ConfigPath: filepath.Join(blocker, "config.toml")})
	if out.Err == nil {
		t.Fatal("expected an error creating the config file")
	}
	if len(f.edited) != 0 {
		t.Fatalf("editor opened despite the error: %v", f.edited)
	}
}

func TestRunPassesEffectInputsToPorts(t *testing.T) {
	f := &fakePorts{name: "Pixel_4"}

	lookup := run(t, f, session.Effect{Kind: session.EffectLookupAvdName, TokenPath: "/home/me/token", Serial: "emulator-5554"})
	if lookup.Name != "Pixel_4" || lookup.Err != nil {
		t.Fatalf("lookup = %+v", lookup)
	}
	run(t, f, session.Effect{Kind: session.EffectStopEmulator, Addr: "10.0.0.2:5038", TokenPath: "/home/me/token", Serial: "emulator-5556"})
	wantADB := [][]string{{"/home/me/token", "emulator-5554"}, {"10.0.0.2:5038", "/home/me/token", "emulator-5556"}}
	if !reflect.DeepEqual(f.adbArgs, wantADB) {
		t.Fatalf("emulator calls = %v, want %v", f.adbArgs, wantADB)
	}

	run(t, f, session.Effect{
		Kind:         session.EffectLaunchEmulator,
		EmulatorPath: "/sdk/emulator",
		Name:         "Pixel_4",
		Variant:      session.VariantColdBoot,
		ExtraFlags:   []string{"-no-boot-anim"},
	})
	wantLaunch := []any{"/sdk/emulator", "Pixel_4", emulator.VariantColdBoot, []string{"-no-boot-anim"}}
	if !reflect.DeepEqual(f.launch, wantLaunch) {
		t.Fatalf("launch = %v, want %v", f.launch, wantLaunch)
	}

	run(t, f, session.Effect{Kind: session.EffectCopyText, Text: "emulator-5554"})
	if !reflect.DeepEqual(f.copied, []string{"emulator-5554"}) {
		t.Fatalf("copied = %v", f.copied)
	}
}

func TestRunLaunchVariantsMatchEmulatorVariants(t *testing.T) {
	cases := map[session.Variant]emulator.Variant{
		session.VariantBoot:     emulator.VariantBoot,
		session.VariantColdBoot: emulator.VariantColdBoot,
		session.VariantNoAudio:  emulator.VariantNoAudio,
	}
	for from, want := range cases {
		f := &fakePorts{}
		run(t, f, session.Effect{Kind: session.EffectLaunchEmulator, Variant: from})
		if got := f.launch[2]; got != want {
			t.Fatalf("session variant %q launched as %q, want %q", from, got, want)
		}
	}
}

func TestRunReportsPortErrors(t *testing.T) {
	boom := errors.New("boom")
	kinds := []session.EffectKind{
		session.EffectLookupAvdName,
		session.EffectStopEmulator,
		session.EffectLaunchEmulator,
	}
	for _, kind := range kinds {
		if out := run(t, &fakePorts{err: boom}, session.Effect{Kind: kind}); !errors.Is(out.Err, boom) {
			t.Fatalf("kind %d error = %v, want %v", kind, out.Err, boom)
		}
	}
}

func TestRunLoadEnvUsesTheExecutorsInputs(t *testing.T) {
	configPath := config.PathIn(t.TempDir())
	x := executor.Executor{
		Ports: (&fakePorts{}).ports(),
		Inputs: environment.Inputs{
			ConfigPath: configPath,
			Lookup:     func(key string) string { return map[string]string{"ANDROID_HOME": "/sdk"}[key] },
			Home:       "/home/me",
		},
	}
	out := x.Run(session.Effect{Kind: session.EffectLoadEnv})
	if out.Err != nil || out.Env.SDKRoot != "/sdk" || out.Env.ConfigPath != configPath {
		t.Fatalf("load env = %+v", out)
	}
}

func TestRunLogAppends(t *testing.T) {
	logPath := filepath.Join(t.TempDir(), "droiddock", "droiddock.log")
	x := executor.Executor{Ports: (&fakePorts{}).ports(), LogPath: logPath}

	for _, message := range []string{"first notice", "second notice"} {
		if out := x.Run(session.Effect{Kind: session.EffectLog, Message: message}); out.Err != nil {
			t.Fatalf("log error = %v", out.Err)
		}
	}
	data, err := os.ReadFile(logPath)
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(string(data)), "\n")
	if len(lines) != 2 || !strings.HasSuffix(lines[0], " first notice") || !strings.HasSuffix(lines[1], " second notice") {
		t.Fatalf("log = %q", data)
	}

	noLog := executor.Executor{Ports: (&fakePorts{}).ports()}
	if out := noLog.Run(session.Effect{Kind: session.EffectLog, Message: "dropped"}); out.Err != nil {
		t.Fatalf("logging without a path = %v", out.Err)
	}
}

func TestRunRefusesLongLivedEffects(t *testing.T) {
	for _, kind := range []session.EffectKind{session.EffectStartTracker, session.EffectArmDeleteTimer} {
		if out := run(t, &fakePorts{}, session.Effect{Kind: kind}); out.Err == nil {
			t.Fatalf("kind %d ran without error", kind)
		}
	}
}

func TestRunStartAtLogin(t *testing.T) {
	fake := &fakePorts{}
	x := executor.Executor{Ports: fake.ports()}

	if out := x.Run(session.Effect{Kind: session.EffectSetStartAtLogin, StartAtLogin: true}); out.Err != nil || !fake.login {
		t.Fatalf("set on: %+v, login %v", out, fake.login)
	}
	if out := x.Run(session.Effect{Kind: session.EffectReadStartAtLogin}); out.Err != nil || !out.On {
		t.Fatalf("read after set on = %+v", out)
	}
	if out := x.Run(session.Effect{Kind: session.EffectSetStartAtLogin, StartAtLogin: false}); out.Err != nil || fake.login {
		t.Fatalf("set off: %+v, login %v", out, fake.login)
	}

	fake.err = errors.New("denied")
	if out := x.Run(session.Effect{Kind: session.EffectReadStartAtLogin}); out.Err == nil {
		t.Fatal("read error not reported")
	}
}
