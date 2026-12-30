package cli

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/spf13/cobra"

	"github.com/baldaworks/acprun/internal/registry"
)

type sources struct {
	Default    string            `json:"default"`
	Registries map[string]string `json:"registries"`
	path       string
}

var sourceName = regexp.MustCompile("^[a-z][a-z0-9-]*$")

func validateSource(name, raw string) error {
	if !sourceName.MatchString(name) || name == "acp" {
		return fmt.Errorf("invalid or reserved registry name %q", name)
	}
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Hostname() == "" || u.User != nil || u.Fragment != "" {
		return fmt.Errorf("registry %q requires an HTTP(S) manifest URL without credentials or fragment", name)
	}
	return nil
}

func loadSources() (*sources, error) {
	s := &sources{Default: "acp", Registries: map[string]string{}}
	path := os.Getenv("ACPRUN_CONFIG")
	if path == "" {
		dir, err := os.UserConfigDir()
		if err != nil {
			return s, nil
		}
		path = filepath.Join(dir, "acprun", "registries.json")
	}
	s.path = path
	data, err := os.ReadFile(path)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	if err == nil {
		if err := json.Unmarshal(data, &s); err != nil {
			return nil, fmt.Errorf("read registry configuration: %w", err)
		}
		if s == nil || s.Registries == nil {
			return nil, errors.New("missing registries map")
		}
		for name, raw := range s.Registries {
			if err := validateSource(name, raw); err != nil {
				return nil, err
			}
		}
	}
	if s.Default != "acp" && s.Registries[s.Default] == "" {
		return nil, fmt.Errorf("unknown default registry %q", s.Default)
	}
	return s, nil
}

func (s *sources) save() error {
	if s.path == "" {
		return errors.New("no user config directory, set ACPRUN_CONFIG")
	}
	data, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	dir := filepath.Dir(s.path)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, ".registries-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, err = f.Write(append(data, '\n'))
	closeErr := f.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Rename(f.Name(), s.path)
}

func (s *sources) urls() map[string]string {
	urls := maps.Clone(s.Registries)
	urls["acp"] = registry.DefaultRegistryURL
	return urls
}

func newRegistryCmd() *cobra.Command {
	cmd := &cobra.Command{Use: "registry", Short: "Manage named ACP registry sources"}
	var asJSON bool
	list := &cobra.Command{Use: "list", Aliases: []string{"ls"}, Args: cobra.NoArgs, Short: "List configured registries", RunE: func(cmd *cobra.Command, args []string) error {
		s, err := loadSources()
		if err != nil {
			return err
		}
		s.Registries = s.urls()
		if asJSON {
			return json.NewEncoder(cmd.OutOrStdout()).Encode(s)
		}
		for _, name := range slices.Sorted(maps.Keys(s.Registries)) {
			marker := ""
			if name == s.Default {
				marker = " (default)"
			}
			cmd.Printf("%s%s\t%s\n", name, marker, s.Registries[name])
		}
		return nil
	}}
	list.Flags().BoolVar(&asJSON, "json", false, "Print registry configuration as JSON")
	cmd.AddCommand(list)
	change := func(cmd *cobra.Command, args []string) error {
		s, err := loadSources()
		if err != nil {
			return err
		}
		name := args[0]
		if cmd.Name() != "add" && s.urls()[name] == "" {
			return fmt.Errorf("unknown registry %q", name)
		}
		switch cmd.Name() {
		case "add":
			if err := validateSource(name, args[1]); err != nil {
				return err
			}
			if s.Registries[name] != "" {
				return fmt.Errorf("registry %q already exists", name)
			}
			s.Registries[name] = args[1]
		case "remove":
			if name == "acp" || name == s.Default {
				return fmt.Errorf("cannot remove built-in or default registry %q", name)
			}
			delete(s.Registries, name)
		case "default":
			s.Default = name
		}
		return s.save()
	}
	cmd.AddCommand(
		&cobra.Command{Use: "add <name> <manifest-url>", Short: "Register a manifest URL", Args: cobra.ExactArgs(2), RunE: change},
		&cobra.Command{Use: "remove <name>", Aliases: []string{"rm"}, Short: "Forget a registry", Args: cobra.ExactArgs(1), RunE: change},
		&cobra.Command{Use: "default <name>", Short: "Choose the default registry", Args: cobra.ExactArgs(1), RunE: change})
	return cmd
}

func registryClient(raw string) *registry.Client {
	return registry.NewClient(registry.ClientOptions{RegistryURL: raw, CacheDir: globals.cacheDir, Offline: globals.offline})
}

func selectRegistry(ref string) (*registry.Client, string, error) {
	s, err := loadSources()
	if err != nil {
		return nil, "", err
	}
	name := globals.registryURL
	if prefix, id, qualified := strings.Cut(ref, "/"); qualified {
		if prefix == "" || id == "" || strings.Contains(id, "/") {
			return nil, "", fmt.Errorf("invalid agent reference %q", ref)
		}
		if name != "" && name != prefix {
			return nil, "", errors.New("agent registry conflicts with --registry")
		}
		name, ref = prefix, id
	} else if name == "" {
		name = os.Getenv("ACP_REGISTRY_URL")
		if name == "" {
			name = s.Default
		}
	}
	raw := s.urls()[name]
	if raw == "" {
		if !strings.HasPrefix(name, "https://") && !strings.HasPrefix(name, "http://") {
			return nil, "", fmt.Errorf("unknown registry %q", name)
		}
		raw = name
	}
	return registryClient(raw), ref, nil
}
