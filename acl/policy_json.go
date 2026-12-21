// SPDX-License-Identifier: MPL-2.0

package acl

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"sort"
)

// maxObjectKeys is the maximum number of keys in one JSON object of a policy.
const maxObjectKeys = 1 << 16

// rule is one decoded rule of a policy: the policy level and the
// capabilities.
type rule struct {
	name         string
	policy       string
	capabilities []string
}

// decodeRules decodes the JSON rules into p (ADR-0034). It reads each level
// as an object of raw values, so it can refuse an unknown key and a key with
// a different case. encoding/json ignores the case of struct field names.
func decodeRules(p *Policy, rules string) error {
	top, err := decodeObject([]byte(rules), "policy")
	if err != nil {
		return err
	}
	for _, key := range sortedKeys(top) {
		if err := decodeTopKey(p, key, top[key]); err != nil {
			return err
		}
	}
	return nil
}

// decodeTopKey decodes the value of one top-level key into p.
func decodeTopKey(p *Policy, key string, raw json.RawMessage) error {
	switch key {
	case "namespace":
		rules, err := decodeKeyed(raw, key)
		for _, r := range rules {
			p.Namespaces = append(p.Namespaces, &NamespacePolicy{Name: r.name, Policy: r.policy, Capabilities: r.capabilities})
		}
		return err
	case "node_pool":
		rules, err := decodeKeyed(raw, key)
		for _, r := range rules {
			p.NodePools = append(p.NodePools, &NodePoolPolicy{Name: r.name, Policy: r.policy, Capabilities: r.capabilities})
		}
		return err
	case "host_volume":
		rules, err := decodeKeyed(raw, key)
		for _, r := range rules {
			p.HostVolumes = append(p.HostVolumes, &HostVolumePolicy{Name: r.name, Policy: r.policy, Capabilities: r.capabilities})
		}
		return err
	case "rbd_volume":
		rules, err := decodeKeyed(raw, key)
		for _, r := range rules {
			p.RBDVolumes = append(p.RBDVolumes, &RBDVolumePolicy{Name: r.name, Policy: r.policy, Capabilities: r.capabilities})
		}
		return err
	case "agent", "node", "operator", "quota":
		r, err := decodeRule(raw, key, false)
		if err != nil {
			return err
		}
		setSimpleRule(p, key, r.policy)
		return nil
	default:
		return fmt.Errorf("policy: unknown key %q", key)
	}
}

// setSimpleRule sets the rule of key, which has only a policy level.
func setSimpleRule(p *Policy, key, policy string) {
	switch key {
	case "agent":
		p.Agent = &AgentPolicy{Policy: policy}
	case "node":
		p.Node = &NodePolicy{Policy: policy}
	case "operator":
		p.Operator = &OperatorPolicy{Policy: policy}
	case "quota":
		p.Quota = &QuotaPolicy{Policy: policy}
	}
}

// decodeKeyed decodes an object of rules keyed by name. The result is in
// the order of the names.
func decodeKeyed(raw json.RawMessage, path string) ([]rule, error) {
	byName, err := decodeObject(raw, path)
	if err != nil {
		return nil, err
	}
	out := make([]rule, 0, len(byName))
	for _, name := range sortedKeys(byName) {
		r, err := decodeRule(byName[name], fmt.Sprintf("%s[%q]", path, name), true)
		if err != nil {
			return nil, err
		}
		r.name = name
		out = append(out, r)
	}
	return out, nil
}

// decodeRule decodes one rule. A keyed rule can also have capabilities.
func decodeRule(raw json.RawMessage, path string, keyed bool) (rule, error) {
	var r rule
	obj, err := decodeObject(raw, path)
	if err != nil {
		return r, err
	}
	for _, key := range sortedKeys(obj) {
		switch {
		case key == "policy":
			err = json.Unmarshal(obj[key], &r.policy)
		case key == "capabilities" && keyed:
			err = json.Unmarshal(obj[key], &r.capabilities)
		default:
			err = errors.New("unknown key")
		}
		if err != nil {
			return r, fmt.Errorf("%s.%s: %w", path, key, err)
		}
	}
	return r, nil
}

// decodeObject decodes data as exactly one JSON object. It refuses a value
// that is not an object, a key that occurs two times, and a second JSON value
// after the object. encoding/json keeps the last value of a key that occurs
// two times, so a reader of the rules can see a different rule.
func decodeObject(data []byte, path string) (map[string]json.RawMessage, error) {
	dec := json.NewDecoder(bytes.NewReader(data))
	tok, err := dec.Token()
	if err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	if d, ok := tok.(json.Delim); !ok || d != '{' {
		return nil, fmt.Errorf("%s: a JSON object is required", path)
	}
	obj := map[string]json.RawMessage{}
	for dec.More() {
		if len(obj) >= maxObjectKeys {
			return nil, fmt.Errorf("%s: the object has more than %d keys", path, maxObjectKeys)
		}
		if err := decodeMember(dec, obj, path); err != nil {
			return nil, err
		}
	}
	if _, err := dec.Token(); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return nil, fmt.Errorf("%s: the text has more than one JSON value", path)
	}
	return obj, nil
}

// decodeMember decodes the next key and its raw value from dec into obj. A
// key that is in obj is an error.
func decodeMember(dec *json.Decoder, obj map[string]json.RawMessage, path string) error {
	tok, err := dec.Token()
	if err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	key, ok := tok.(string)
	if !ok {
		return fmt.Errorf("%s: a key is required, not %v", path, tok)
	}
	if _, dup := obj[key]; dup {
		return fmt.Errorf("%s: the key %q occurs more than one time", path, key)
	}
	var raw json.RawMessage
	if err := dec.Decode(&raw); err != nil {
		return fmt.Errorf("%s[%q]: %w", path, key, err)
	}
	obj[key] = raw
	return nil
}

// sortedKeys returns the keys of m in order.
func sortedKeys(m map[string]json.RawMessage) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}
