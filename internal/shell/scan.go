package shell

import (
	"fmt"
	"log"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// pluginOpener is OpenPlugin; tests swap it to assert Load does not block.
// settingsOpener maps a settings-only library and leaves it loaded.
var (
	pluginOpener      = OpenPlugin
	settingsOpener    = openSettings
	settingsOnlyCheck = settingsOnly
)

// PluginDir is the only place the host dlopens C ABI .so apps from.
const PluginDir = "/usr/lib/cargadgetd/plugins"

const shellLibPrefix = "libcargadgetd_shell_"

func ListShellIDs(dir string) []string {
	if dir == "" {
		return nil
	}
	ents, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	var ids []string
	for _, e := range ents {
		if e.IsDir() {
			continue
		}
		id, ok := shellIDFromBasename(e.Name())
		if !ok {
			continue
		}
		ids = append(ids, id)
	}
	sort.Strings(ids)
	return ids
}

func shellIDFromBasename(name string) (string, bool) {
	if !strings.HasPrefix(name, shellLibPrefix) || !strings.HasSuffix(name, ".so") {
		return "", false
	}
	id := strings.TrimSuffix(name[len(shellLibPrefix):], ".so")
	if !validAppID(id) {
		return "", false
	}
	return id, true
}

// ListPlugins returns libcargadgetd_app_<id>.so paths. Other .so files in the
// directory (a bare music.so, a shell plugin) are not apps. The first
// directory wins per basename.
func ListPlugins(dirs []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, dir := range dirs {
		if dir == "" {
			continue
		}
		ents, err := os.ReadDir(dir)
		if err != nil {
			continue
		}
		for _, e := range ents {
			if e.IsDir() {
				continue
			}
			name := e.Name()
			if _, err := appIDFromBasename(name); err != nil {
				continue
			}
			if seen[name] {
				continue
			}
			seen[name] = true
			out = append(out, filepath.Join(dir, name))
		}
	}
	return out
}

// Load lists libcargadgetd_app_<id>.so files and dlopens in the background so
// USB/session startup is not blocked. Each app is attached after dlopen, then
// handed to the shell once its init returns. Duplicate ids are skipped.
// A settings-only library (settings_count, no draw) is mapped with RTLD_GLOBAL
// so the settings app can dlsym it, and is not attached as an app.
// WaitLoad waits until every dlopen has finished (ok or skip).
func Load(s *Shell, dirs []string) []string {
	type job struct{ path, id string }
	var jobs []job
	var settings []string
	var ids []string
	for _, path := range ListPlugins(dirs) {
		if settingsOnlyCheck(path) {
			settings = append(settings, path)
			continue
		}
		id, err := AppIDFromFile(path)
		if err != nil {
			log.Printf("shell: skip %s: %v", path, err)
			continue
		}
		if s.Has(id) {
			continue
		}
		ids = append(ids, id)
		jobs = append(jobs, job{path: path, id: id})
	}
	if len(jobs) == 0 && len(settings) == 0 {
		return ids
	}
	total := len(settings) + len(jobs)
	s.loadWG.Add(1)
	go func() {
		defer s.loadWG.Done()
		n := 0
		for _, path := range settings {
			n++
			id, err := appIDFromBasename(path)
			if err != nil {
				id = filepath.Base(path)
			}
			s.SetBoot(fmt.Sprintf("loading %s (%d/%d)", id, n, total))
			if err := settingsOpener(path); err != nil {
				log.Printf("shell: settings %s: %v", path, err)
				continue
			}
			log.Printf("shell: settings %s", path)
		}
		for _, j := range jobs {
			n++
			s.SetBoot(fmt.Sprintf("loading %s (%d/%d)", j.id, n, total))
			a, err := pluginOpener(j.path)
			if err != nil {
				log.Printf("shell: skip %s: %v", j.path, err)
				continue
			}
			log.Printf("shell: loaded %s (%s)", a.ID, a.Name)
			s.attach(a)
		}
	}()
	return ids
}
