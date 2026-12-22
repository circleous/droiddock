package environment

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/circleous/droiddock/internal/config"
	"github.com/circleous/droiddock/internal/platform"
)

func vars(values map[string]string) func(string) string {
	return func(key string) string { return values[key] }
}

// configFile writes contents as a config file and returns its path. Empty
// contents leave no file, as on first run.
func configFile(t *testing.T, contents string) string {
	t.Helper()
	path := config.PathIn(t.TempDir())
	if contents == "" {
		return path
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(contents), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestLoadSDKRootPrecedence(t *testing.T) {
	home := "/home/me"
	cases := []struct {
		name   string
		config string
		vars   map[string]string
		want   string
	}{
		{
			name:   "config file beats variables",
			config: `androidSDKPath = "/from/config"`,
			vars:   map[string]string{"ANDROID_HOME": "/from/home", "ANDROID_SDK_ROOT": "/from/root"},
			want:   "/from/config",
		},
		{
			name: "ANDROID_HOME beats ANDROID_SDK_ROOT",
			vars: map[string]string{"ANDROID_HOME": "/from/home", "ANDROID_SDK_ROOT": "/from/root"},
			want: "/from/home",
		},
		{
			name: "ANDROID_SDK_ROOT",
			vars: map[string]string{"ANDROID_SDK_ROOT": "/from/root"},
			want: "/from/root",
		},
		{
			name:   "blank values fall through",
			config: `androidSDKPath = "  "`,
			vars:   map[string]string{"ANDROID_HOME": " ", "ANDROID_SDK_ROOT": "/from/root"},
			want:   "/from/root",
		},
		{
			name: "platform default",
			vars: map[string]string{},
			want: platform.DefaultSDKRoot(home, vars(nil)),
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			env, err := Load(Inputs{ConfigPath: configFile(t, tc.config), Lookup: vars(tc.vars), Home: home})
			if err != nil {
				t.Fatalf("Load() error = %v", err)
			}
			if env.SDKRoot != tc.want {
				t.Fatalf("SDK root = %q, want %q", env.SDKRoot, tc.want)
			}
			if env.ADBPath != filepath.Join(tc.want, "platform-tools", platform.Exe("adb")) ||
				env.EmulatorPath != filepath.Join(tc.want, "emulator", platform.Exe("emulator")) {
				t.Fatalf("tool paths = %q, %q", env.ADBPath, env.EmulatorPath)
			}
		})
	}
}

func TestLoadResolvesEveryField(t *testing.T) {
	path := configFile(t, `androidSDKPath = "/sdk"
launchFlags = ["-no-boot-anim"]
adbServerAddress = "10.0.0.2"
adbServerPort = 5038
`)
	env, err := Load(Inputs{
		ConfigPath: path,
		Lookup:     vars(map[string]string{"ANDROID_AVD_HOME": "/avds"}),
		Home:       "/home/me",
	})
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	want := Env{
		SDKRoot:       "/sdk",
		ADBPath:       filepath.Join("/sdk", "platform-tools", platform.Exe("adb")),
		EmulatorPath:  filepath.Join("/sdk", "emulator", platform.Exe("emulator")),
		AVDHome:       "/avds",
		ADBServerAddr: "10.0.0.2:5038",
		LaunchFlags:   []string{"-no-boot-anim"},
		ConfigPath:    path,

		ConsoleTokenPath: filepath.Join("/home/me", ".emulator_console_auth_token"),
	}
	if !reflect.DeepEqual(env, want) {
		t.Fatalf("Load() = %+v, want %+v", env, want)
	}
}

func TestLoadFirstRunCreatesConfig(t *testing.T) {
	path := configFile(t, "")
	env, err := Load(Inputs{ConfigPath: path, Lookup: vars(nil), Home: "/home/me"})
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("config file not created: %v", err)
	}
	if env.AVDHome != filepath.Join("/home/me", ".android", "avd") || env.ADBServerAddr != "127.0.0.1:5037" {
		t.Fatalf("defaults = %+v", env)
	}
}

func TestLoadMalformedConfigFallsBackToDefaults(t *testing.T) {
	path := configFile(t, `androidSDKPath = "/from/config"
launchFlags = [`)
	env, err := Load(Inputs{
		ConfigPath: path,
		Lookup:     vars(map[string]string{"ANDROID_HOME": "/from/home"}),
		Home:       "/home/me",
	})
	if err == nil || !strings.HasPrefix(err.Error(), "parse config "+path) {
		t.Fatalf("error = %v, want a parse error naming %s", err, path)
	}
	if env.SDKRoot != "/from/home" || env.LaunchFlags != nil || env.ConfigPath != path {
		t.Fatalf("fallback = %+v, want the Environment of an empty config", env)
	}
}

func TestLoadReportsMissingInputs(t *testing.T) {
	t.Run("no user home", func(t *testing.T) {
		env, err := Load(Inputs{ConfigPath: configFile(t, ""), Lookup: vars(nil)})
		if err == nil || !strings.Contains(err.Error(), "user home directory unavailable") {
			t.Fatalf("error = %v", err)
		}
		if env.AVDHome != "" || env.ConsoleTokenPath != "" {
			t.Fatalf("AVD home %q, console token %q; want neither instead of a relative path", env.AVDHome, env.ConsoleTokenPath)
		}
	})

	t.Run("no user home but ANDROID_AVD_HOME", func(t *testing.T) {
		env, err := Load(Inputs{
			ConfigPath: configFile(t, ""),
			Lookup:     vars(map[string]string{"ANDROID_AVD_HOME": "/avds", "ANDROID_HOME": "/sdk"}),
		})
		if err != nil || env.AVDHome != "/avds" {
			t.Fatalf("Load() = %+v, %v", env, err)
		}
	})

	t.Run("no config path", func(t *testing.T) {
		_, err := Load(Inputs{Lookup: vars(nil), Home: "/home/me"})
		if err == nil || err.Error() != "config path unavailable" {
			t.Fatalf("error = %v", err)
		}
	})
}
