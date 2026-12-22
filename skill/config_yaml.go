package skill

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"

	"gopkg.in/yaml.v3"
)

// Edit the syntax tree instead of re-encoding a map. A user's other providers,
// comments and nested settings are independent of the Blazium entry.
func yamlServers(path, key string) (*yaml.Node, *yaml.Node, error) {
	raw, err := os.ReadFile(path)
	if err != nil && !os.IsNotExist(err) {
		return nil, nil, err
	}
	if len(bytes.TrimSpace(raw)) == 0 {
		raw = []byte("{}\n")
	}
	decoder := yaml.NewDecoder(bytes.NewReader(raw))
	var doc yaml.Node
	if err = decoder.Decode(&doc); errors.Is(err, io.EOF) {
		// A comments-only config should remain a valid starting point.
		decoder = yaml.NewDecoder(bytes.NewReader(append(raw, '\n', '{', '}', '\n')))
		err = decoder.Decode(&doc)
	}
	if err != nil {
		return nil, nil, err
	}
	if err = decoder.Decode(&yaml.Node{}); !errors.Is(err, io.EOF) {
		return nil, nil, fmt.Errorf("expected a single YAML document in %q", path)
	}
	if len(doc.Content) != 1 {
		return nil, nil, fmt.Errorf("empty YAML document in %q", path)
	}
	root := doc.Content[0]
	if root.Kind != yaml.MappingNode {
		return nil, nil, fmt.Errorf("expected a YAML mapping in %q", path)
	}
	var mapping *yaml.Node
	for i := 0; i < len(root.Content); i += 2 {
		if root.Content[i].Value != key {
			continue
		}
		if value := root.Content[i+1]; value.Tag == "!!null" {
			value.Kind = yaml.MappingNode
			value.Tag = "!!map"
			value.Value = ""
		}
		if mapping != nil || root.Content[i+1].Kind != yaml.MappingNode {
			return nil, nil, fmt.Errorf("expected a single %s mapping in %q", key, path)
		}
		mapping = root.Content[i+1]
	}
	if mapping == nil {
		mapping = &yaml.Node{Kind: yaml.MappingNode}
		root.Style = 0
		root.Content = append(root.Content, &yaml.Node{Kind: yaml.ScalarNode, Value: key}, mapping)
	}
	return &doc, mapping, nil
}

func yamlIndex(mapping *yaml.Node) int {
	for i := 0; i < len(mapping.Content); i += 2 {
		if mapping.Content[i].Value == "blazium" {
			return i
		}
	}
	return -1
}

func hasYAMLServer(path, key string) bool {
	_, servers, err := yamlServers(path, key)
	return err == nil && yamlIndex(servers) >= 0
}

func editYAMLServer(path, key string, value map[string]any) (bool, error) {
	doc, servers, err := yamlServers(path, key)
	if err != nil {
		return false, err
	}
	i := yamlIndex(servers)
	if value == nil {
		if i < 0 {
			return false, nil
		}
		servers.Content = append(servers.Content[:i], servers.Content[i+2:]...)
	} else {
		var encoded yaml.Node
		if err := encoded.Encode(value); err != nil {
			return false, err
		}
		if i >= 0 {
			servers.Content[i+1] = &encoded
		} else {
			servers.Content = append(servers.Content, &yaml.Node{Kind: yaml.ScalarNode, Value: "blazium"}, &encoded)
		}
	}
	buf, err := yaml.Marshal(doc)
	if err != nil {
		return false, err
	}
	return true, atomicWriteFile(path, buf)
}
