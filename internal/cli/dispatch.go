package cli

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"

	"scope-web-mcp/internal/config"
	"scope-web-mcp/internal/server"
)

// Variables that get replaced by init() with real implementations.
var runServer = func() error { return errors.New("server not yet implemented") }
var runInstall = func([]string) error { return errors.New("install not yet implemented") }
var runDoctor = func([]string) error { return errors.New("doctor not yet implemented") }
var runConfig = func([]string) error { return errors.New("config not yet implemented") }
var runGuard = func([]string) error { return errors.New("hook-guard not yet implemented") }

func init() {
	// Wire up the real implementations
	runServer = realRunServer
	runInstall = realRunInstall
	runDoctor = realRunDoctor
	runConfig = realRunConfig
	runGuard = realRunGuard
}

func realRunServer() error {
	return server.Run()
}

func realRunInstall(args []string) error {
	cfgPath := config.ResolveConfigPath("")
	path, created, err := config.EnsureUserConfig(cfgPath)
	if err != nil {
		return fmt.Errorf("init: %w", err)
	}
	if created {
		fmt.Printf("Created: %s\n", path)
	} else {
		fmt.Printf("Exists: %s\n", path)
	}
	fmt.Println("Initialization complete. Add this server to your MCP client config:")
	fmt.Printf("  command: %s\n", os.Args[0])
	return nil
}

func realRunDoctor(args []string) error {
	cfgPath := config.ResolveConfigPath("")
	data, err := os.ReadFile(cfgPath)
	if err != nil {
		fmt.Printf("Config: NOT FOUND (%s)\n", cfgPath)
		fmt.Println("Run `cc-web-mcp init` to create it.")
	} else {
		fmt.Printf("Config: OK (%s)\n", cfgPath)
		var cfgMap map[string]any
		json.Unmarshal(data, &cfgMap)
		if providers, ok := cfgMap["search_providers"]; ok {
			fmt.Printf("Search providers: %v\n", providers)
		}
	}
	fmt.Println("cc-web doctor: check complete.")
	return nil
}

func realRunConfig(args []string) error {
	cfgPath := config.ResolveConfigPath("")
	if len(args) == 0 || args[0] == "path" {
		fmt.Println(cfgPath)
		return nil
	}
	switch args[0] {
	case "show":
		data, err := os.ReadFile(cfgPath)
		if err != nil {
			def, _ := config.DefaultConfigJSON()
			fmt.Println(string(def))
		} else {
			fmt.Println(string(data))
		}
	case "init":
		path, created, err := config.EnsureUserConfig(cfgPath)
		if err != nil {
			return err
		}
		if created {
			fmt.Printf("Created: %s\n", path)
		} else {
			fmt.Printf("Exists: %s\n", path)
		}
	default:
		return fmt.Errorf("unknown config command: %s", args[0])
	}
	return nil
}

func realRunGuard(args []string) error {
	// Read JSON from stdin
	var input map[string]any
	if err := json.NewDecoder(os.Stdin).Decode(&input); err != nil {
		// Not JSON - just pass through
		return nil
	}

	// Model detection from Claude Code hook
	modelName := ""
	if msg, ok := input["message"].(map[string]any); ok {
		if role, ok := msg["role"].(string); ok {
			_ = role
		}
	}
	_ = modelName

	// Default: allow all
	output := map[string]any{
		"hookEventName":     "PreToolUse",
		"permissionDecision": "allow",
	}
	data, _ := json.Marshal(output)
	fmt.Println(string(data))
	return nil
}
