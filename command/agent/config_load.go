// SPDX-License-Identifier: MPL-2.0

package agent

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"cuelang.org/go/cue"
	invariant "github.com/infrashift/openronin/helper/assert"
	"github.com/infrashift/openronin/internal/cueconfig"
)

// configName is the name of the agent configuration in the errors.
const configName = "agent configuration"

// maxConfigFiles is the maximum count of files that one load reads.
const maxConfigFiles = 256

// agentSetFields returns the top-level fields of Config that the agent sets.
// A file cannot set them.
func agentSetFields() []string {
	return []string{"DevMode", "Files", "Version"}
}

// LoadConfig reads the CUE and JSON files at paths, unifies them with the
// tags, and decodes the result into base (ADR-0021). A path is a file or a
// directory. In a directory, LoadConfig reads the files with the extension
// .cue or .json, in name order. A value in a file replaces the value of base.
// Two files that give different values to one field are a conflict, and
// LoadConfig returns an error. A tag that no file declares is an error.
func LoadConfig(paths, tags []string, base *Config) (*Config, error) {
	invariant.That(base != nil, "LoadConfig: base is nil")
	texts, files, err := configTexts(paths)
	if err != nil {
		return nil, err
	}
	if len(texts) == 0 && len(tags) > 0 {
		return nil, errors.New("-t needs a configuration file that declares the tag")
	}
	if len(texts) > 0 {
		v, uerr := cueconfig.Unify(configName, texts, tags)
		if uerr != nil {
			return nil, uerr
		}
		if cerr := checkFileFields(v); cerr != nil {
			return nil, cerr
		}
		if derr := cueconfig.DecodeValue(configName, v, base); derr != nil {
			return nil, derr
		}
		base.Files = files
	}
	if ferr := base.finish(); ferr != nil {
		return nil, ferr
	}
	return base, nil
}

// checkFileFields returns an error when the value v sets a field that only
// the agent sets, or has a null value.
func checkFileFields(v cue.Value) error {
	for _, name := range agentSetFields() {
		if v.LookupPath(cue.MakePath(cue.Str(name))).Exists() {
			return fmt.Errorf("%s: the agent sets the field %s; a file cannot set it", configName, name)
		}
	}
	var nullPath string
	v.Walk(func(f cue.Value) bool {
		if nullPath == "" && f.IsNull() {
			nullPath = f.Path().String()
		}
		return nullPath == ""
	}, nil)
	if nullPath != "" {
		return fmt.Errorf("%s: %s is null; remove the field to use the default", configName, nullPath)
	}
	return nil
}

// configTexts reads the configuration files at paths. It returns the texts
// and the names of the files, in the order of the load.
func configTexts(paths []string) ([]cueconfig.Text, []string, error) {
	var files []string
	for _, path := range paths {
		found, err := configFiles(path)
		if err != nil {
			return nil, nil, err
		}
		files = append(files, found...)
		if len(files) > maxConfigFiles {
			return nil, nil, fmt.Errorf("%s: more than %d files", configName, maxConfigFiles)
		}
	}
	texts := make([]cueconfig.Text, 0, len(files))
	for _, f := range files {
		data, err := readConfigFile(f)
		if err != nil {
			return nil, nil, err
		}
		texts = append(texts, cueconfig.Text{Name: f, Data: data})
	}
	return texts, files, nil
}

// configFiles returns path when it is a file. When path is a directory, it
// returns the files of the directory with the extension .cue or .json, in name
// order. It ignores the subdirectories and the temporary files of editors.
func configFiles(path string) ([]string, error) {
	path = filepath.Clean(path)
	fi, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	if !fi.IsDir() {
		return []string{path}, nil
	}
	entries, err := os.ReadDir(path)
	if err != nil {
		return nil, err
	}
	var files []string
	for _, e := range entries {
		name := e.Name()
		ext := filepath.Ext(name)
		if e.IsDir() || isTemporaryFile(name) || (ext != ".cue" && ext != ".json") {
			continue
		}
		files = append(files, filepath.Join(path, name))
	}
	return files, nil
}

// readConfigFile returns the text of the file at path. The size limit is
// cueconfig.MaxTextBytes.
func readConfigFile(path string) (string, error) {
	fi, err := os.Stat(path)
	if err != nil {
		return "", err
	}
	if !fi.Mode().IsRegular() {
		return "", fmt.Errorf("%s: not a regular file", path)
	}
	if fi.Size() > cueconfig.MaxTextBytes {
		return "", fmt.Errorf("%s: %d bytes; the limit is %d", path, fi.Size(), cueconfig.MaxTextBytes)
	}
	data, err := os.ReadFile(path) //nolint:gosec // G304: the operator gives the configuration files.
	if err != nil {
		return "", err
	}
	return string(data), nil
}

// isTemporaryFile returns true when name is a temporary file of vim or emacs.
func isTemporaryFile(name string) bool {
	return strings.HasSuffix(name, "~") || // vim
		strings.HasPrefix(name, ".#") || // emacs
		(strings.HasPrefix(name, "#") && strings.HasSuffix(name, "#")) // emacs
}

// maxSecretFileBytes is the size limit of a file that holds a token.
const maxSecretFileBytes = 64 << 10

// readSecretFile returns the text of the file at path without the white
// space at the start and at the end. The text must not be empty.
func readSecretFile(field, path string) (string, error) {
	fi, err := os.Stat(path)
	if err != nil {
		return "", fmt.Errorf("%s: %w", field, err)
	}
	if !fi.Mode().IsRegular() || fi.Size() > maxSecretFileBytes {
		return "", fmt.Errorf("%s: %s must be a regular file of at most %d bytes", field, path, maxSecretFileBytes)
	}
	data, err := os.ReadFile(path) //nolint:gosec // G304: the operator gives the path of the token file.
	if err != nil {
		return "", fmt.Errorf("%s: %w", field, err)
	}
	secret := strings.TrimSpace(string(data))
	if secret == "" {
		return "", fmt.Errorf("%s: %s is empty", field, path)
	}
	return secret, nil
}

// secretFromFile sets *secret from the file at path. A configuration must
// not set both the secret and its file.
func secretFromFile(field string, secret *string, path string) error {
	if path == "" {
		return nil
	}
	if *secret != "" {
		return fmt.Errorf("%s: set the token or the token file, not both", field)
	}
	s, err := readSecretFile(field, path)
	if err != nil {
		return err
	}
	*secret = s
	return nil
}

// readSecretFiles reads the token files of Vault, Consul and ACL
// replication into their token fields.
func (c *Config) readSecretFiles() error {
	if c.Vault != nil {
		if err := secretFromFile("Vault.TokenFile", &c.Vault.Token, c.Vault.TokenFile); err != nil {
			return err
		}
	}
	if c.Consul != nil {
		if err := secretFromFile("Consul.TokenFile", &c.Consul.Token, c.Consul.TokenFile); err != nil {
			return err
		}
	}
	if c.ACL != nil {
		return secretFromFile("ACL.ReplicationTokenFile", &c.ACL.ReplicationToken, c.ACL.ReplicationTokenFile)
	}
	return nil
}

// finish sets the values that come from other fields of c, and reads the
// token files.
func (c *Config) finish() error {
	if err := c.readSecretFiles(); err != nil {
		return fmt.Errorf("%s: %w", configName, err)
	}
	if c.Telemetry != nil && c.Telemetry.CollectionInterval != "" {
		d, err := time.ParseDuration(c.Telemetry.CollectionInterval)
		if err != nil {
			return fmt.Errorf("%s: Telemetry.CollectionInterval: %w", configName, err)
		}
		c.Telemetry.collectionInterval = d
	}
	if c.Client != nil {
		finalizeClientTemplateConfig(c)
	}
	return nil
}

// finalizeClientTemplateConfig sets each part of the client template
// configuration that has only zero values to nil. The code that uses the
// configuration expects nil for these parts.
func finalizeClientTemplateConfig(config *Config) {
	tc := config.Client.TemplateConfig
	if tc == nil {
		return
	}
	if tc.Wait.IsEmpty() {
		tc.Wait = nil
	}
	if tc.WaitBounds.IsEmpty() {
		tc.WaitBounds = nil
	}
	if tc.ConsulRetry.IsEmpty() {
		tc.ConsulRetry = nil
	}
	if tc.VaultRetry.IsEmpty() {
		tc.VaultRetry = nil
	}
	if tc.NomadRetry.IsEmpty() {
		tc.NomadRetry = nil
	}
	if tc.IsEmpty() {
		config.Client.TemplateConfig = nil
	}
}

// Redacted returns a copy of c without the values of the secret fields.
func (c *Config) Redacted() *Config {
	r := c.Copy()
	if r == nil {
		return nil
	}
	const redacted = "<redacted>"
	if r.Vault != nil && r.Vault.Token != "" {
		r.Vault.Token = redacted
	}
	if r.ACL != nil && r.ACL.ReplicationToken != "" {
		r.ACL.ReplicationToken = redacted
	}
	if r.Consul != nil && r.Consul.Token != "" {
		r.Consul.Token = redacted
	}
	if r.Server != nil && r.Server.EncryptKey != "" {
		r.Server.EncryptKey = redacted
	}
	if r.Telemetry != nil && r.Telemetry.CirconusAPIToken != "" {
		r.Telemetry.CirconusAPIToken = redacted
	}
	return r
}
