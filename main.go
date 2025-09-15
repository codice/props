// Modern Props - A Go tool for managing Java-style properties files
package main

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

const version = "2.0.0"

// Properties represents a set of key-value properties
type Properties struct {
	props    map[string]string
	comments map[string]string // Comments associated with keys
	order    []string          // Preserve insertion order
}

// NewProperties creates a new Properties instance
func NewProperties() *Properties {
	return &Properties{
		props:    make(map[string]string),
		comments: make(map[string]string),
		order:    make([]string, 0),
	}
}

// Set adds or updates a property
func (p *Properties) Set(key, value string) {
	if _, exists := p.props[key]; !exists {
		p.order = append(p.order, key)
	}
	p.props[key] = value
}

// Get retrieves a property value
func (p *Properties) Get(key string) (string, bool) {
	value, exists := p.props[key]
	return value, exists
}

// GetDefault retrieves a property value with a default fallback
func (p *Properties) GetDefault(key, defaultValue string) string {
	if value, exists := p.props[key]; exists {
		return value
	}
	return defaultValue
}

// Delete removes a property
func (p *Properties) Delete(key string) {
	delete(p.props, key)
	delete(p.comments, key)
	for i, k := range p.order {
		if k == key {
			p.order = append(p.order[:i], p.order[i+1:]...)
			break
		}
	}
}

// Keys returns all property keys in insertion order
func (p *Properties) Keys() []string {
	return append([]string(nil), p.order...)
}

// Size returns the number of properties
func (p *Properties) Size() int {
	return len(p.props)
}

// SetComment adds a comment for a key
func (p *Properties) SetComment(key, comment string) {
	p.comments[key] = comment
}

// LoadFromFile loads properties from a file
func (p *Properties) LoadFromFile(filename string) error {
	file, err := os.Open(filename)
	if err != nil {
		return fmt.Errorf("failed to open file %s: %w", filename, err)
	}
	defer file.Close()

	return p.Load(file)
}

// Load properties from an io.Reader
func (p *Properties) Load(reader io.Reader) error {
	scanner := bufio.NewScanner(reader)
	lineNumber := 0
	var currentComment strings.Builder

	for scanner.Scan() {
		lineNumber++
		line := strings.TrimSpace(scanner.Text())

		// Handle comments
		if strings.HasPrefix(line, "#") || strings.HasPrefix(line, "!") {
			if currentComment.Len() > 0 {
				currentComment.WriteString("\n")
			}
			currentComment.WriteString(line)
			continue
		}

		// Skip empty lines
		if line == "" {
			currentComment.Reset()
			continue
		}

		// Handle line continuations
		for strings.HasSuffix(line, "\\") {
			line = line[:len(line)-1] // Remove trailing backslash
			if scanner.Scan() {
				lineNumber++
				line += strings.TrimLeftFunc(scanner.Text(), func(r rune) bool {
					return r == ' ' || r == '\t'
				})
			}
		}

		// Parse key-value pair
		key, value, err := p.parseKeyValue(line)
		if err != nil {
			return fmt.Errorf("line %d: %w", lineNumber, err)
		}

		if key != "" {
			p.Set(key, value)
			if currentComment.Len() > 0 {
				p.SetComment(key, currentComment.String())
				currentComment.Reset()
			}
		}
	}

	return scanner.Err()
}

// parseKeyValue parses a line into key and value
func (p *Properties) parseKeyValue(line string) (string, string, error) {
	// Find separator (=, :, or whitespace)
	separatorRegex := regexp.MustCompile(`(?:[=:]|[\s]+)`)
	indices := separatorRegex.FindStringIndex(line)

	if indices == nil {
		// No separator found, treat entire line as key with empty value
		return p.unescapeKey(line), "", nil
	}

	key := strings.TrimSpace(line[:indices[0]])
	value := strings.TrimSpace(line[indices[1]:])

	// Remove quotes if present
	if len(value) >= 2 {
		if (strings.HasPrefix(value, `"`) && strings.HasSuffix(value, `"`)) ||
			(strings.HasPrefix(value, `'`) && strings.HasSuffix(value, `'`)) {
			value = value[1 : len(value)-1]
		}
	}

	return p.unescapeKey(key), p.unescapeValue(value), nil
}

// unescapeKey unescapes a property key
func (p *Properties) unescapeKey(key string) string {
	// Unescape common escape sequences in keys
	key = strings.ReplaceAll(key, `\ `, ` `)
	key = strings.ReplaceAll(key, `\:`, `:`)
	key = strings.ReplaceAll(key, `\=`, `=`)
	key = strings.ReplaceAll(key, `\\`, `\`)
	return key
}

// unescapeValue unescapes a property value
func (p *Properties) unescapeValue(value string) string {
	// Unescape common escape sequences
	value = strings.ReplaceAll(value, `\n`, "\n")
	value = strings.ReplaceAll(value, `\r`, "\r")
	value = strings.ReplaceAll(value, `\t`, "\t")
	value = strings.ReplaceAll(value, `\\`, `\`)
	
	// Handle Unicode escapes (\uXXXX)
	unicodeRegex := regexp.MustCompile(`\\u([0-9a-fA-F]{4})`)
	value = unicodeRegex.ReplaceAllStringFunc(value, func(match string) string {
		hex := match[2:] // Remove \u prefix
		if code, err := strconv.ParseInt(hex, 16, 32); err == nil {
			return string(rune(code))
		}
		return match // Return original if parsing fails
	})
	
	return value
}

// SaveToFile saves properties to a file
func (p *Properties) SaveToFile(filename string) error {
	// Create directory if it doesn't exist
	if dir := filepath.Dir(filename); dir != "." {
		if err := os.MkdirAll(dir, 0755); err != nil {
			return fmt.Errorf("failed to create directory: %w", err)
		}
	}

	file, err := os.Create(filename)
	if err != nil {
		return fmt.Errorf("failed to create file %s: %w", filename, err)
	}
	defer file.Close()

	return p.Save(file)
}

// Save writes properties to an io.Writer
func (p *Properties) Save(writer io.Writer) error {
	for _, key := range p.order {
		value := p.props[key]

		// Write comment if exists
		if comment, exists := p.comments[key]; exists {
			if _, err := fmt.Fprintln(writer, comment); err != nil {
				return err
			}
		}

		// Escape key and value
		escapedKey := p.escapeKey(key)
		escapedValue := p.escapeValue(value)

		if _, err := fmt.Fprintf(writer, "%s=%s\n", escapedKey, escapedValue); err != nil {
			return err
		}
	}

	return nil
}

// escapeKey escapes a property key
func (p *Properties) escapeKey(key string) string {
	key = strings.ReplaceAll(key, `\`, `\\`)
	key = strings.ReplaceAll(key, ` `, `\ `)
	key = strings.ReplaceAll(key, `:`, `\:`)
	key = strings.ReplaceAll(key, `=`, `\=`)
	return key
}

// escapeValue escapes a property value
func (p *Properties) escapeValue(value string) string {
	value = strings.ReplaceAll(value, `\`, `\\`)
	value = strings.ReplaceAll(value, "\n", `\n`)
	value = strings.ReplaceAll(value, "\r", `\r`)
	value = strings.ReplaceAll(value, "\t", `\t`)
	return value
}

// Command implementations
func getCommand(args []string) {
	if len(args) < 2 {
		fmt.Fprintf(os.Stderr, "Usage: props get <key> <filepath>\n")
		os.Exit(1)
	}

	key := args[0]
	filepath := args[1]

	props := NewProperties()
	if err := props.LoadFromFile(filepath); err != nil {
		fmt.Fprintf(os.Stderr, "Error loading file: %v\n", err)
		os.Exit(1)
	}

	if value, exists := props.Get(key); exists {
		fmt.Printf("%s\n", value)
	} else {
		fmt.Fprintf(os.Stderr, "Property not found: %s\n", key)
		os.Exit(1)
	}
}

func setCommand(args []string) {
	if len(args) < 3 {
		fmt.Fprintf(os.Stderr, "Usage: props set <key> <value> <filepath>\n")
		os.Exit(1)
	}

	key := args[0]
	value := args[1]
	filepath := args[2]

	props := NewProperties()
	// Load existing file if it exists
	if _, err := os.Stat(filepath); err == nil {
		if err := props.LoadFromFile(filepath); err != nil {
			fmt.Fprintf(os.Stderr, "Error loading file: %v\n", err)
			os.Exit(1)
		}
	}

	props.Set(key, value)

	if err := props.SaveToFile(filepath); err != nil {
		fmt.Fprintf(os.Stderr, "Error saving file: %v\n", err)
		os.Exit(1)
	}

	fmt.Printf("Set %s = %s in %s\n", key, value, filepath)
}

func deleteCommand(args []string) {
	if len(args) < 2 {
		fmt.Fprintf(os.Stderr, "Usage: props delete <key> <filepath>\n")
		os.Exit(1)
	}

	key := args[0]
	filepath := args[1]

	props := NewProperties()
	if err := props.LoadFromFile(filepath); err != nil {
		fmt.Fprintf(os.Stderr, "Error loading file: %v\n", err)
		os.Exit(1)
	}

	if _, exists := props.Get(key); !exists {
		fmt.Fprintf(os.Stderr, "Property not found: %s\n", key)
		os.Exit(1)
	}

	props.Delete(key)

	if err := props.SaveToFile(filepath); err != nil {
		fmt.Fprintf(os.Stderr, "Error saving file: %v\n", err)
		os.Exit(1)
	}

	fmt.Printf("Deleted %s from %s\n", key, filepath)
}

func listCommand(args []string) {
	if len(args) < 1 {
		fmt.Fprintf(os.Stderr, "Usage: props list <filepath> [prefix]\n")
		os.Exit(1)
	}

	filepath := args[0]
	prefix := ""
	if len(args) > 1 {
		prefix = args[1]
	}

	props := NewProperties()
	if err := props.LoadFromFile(filepath); err != nil {
		fmt.Fprintf(os.Stderr, "Error loading file: %v\n", err)
		os.Exit(1)
	}

	count := 0
	for _, key := range props.Keys() {
		if prefix == "" || strings.HasPrefix(key, prefix) {
			value, _ := props.Get(key)
			fmt.Printf("%s=%s\n", key, value)
			count++
		}
	}

	if prefix != "" {
		fmt.Fprintf(os.Stderr, "Listed %d properties with prefix '%s'\n", count, prefix)
	} else {
		fmt.Fprintf(os.Stderr, "Listed %d properties\n", count)
	}
}

func sortCommand(args []string) {
	if len(args) < 1 {
		fmt.Fprintf(os.Stderr, "Usage: props sort <filepath> [output_filepath]\n")
		os.Exit(1)
	}

	inputPath := args[0]
	outputPath := inputPath
	if len(args) > 1 {
		outputPath = args[1]
	}

	props := NewProperties()
	if err := props.LoadFromFile(inputPath); err != nil {
		fmt.Fprintf(os.Stderr, "Error loading file: %v\n", err)
		os.Exit(1)
	}

	// Create new properties with sorted keys
	sortedProps := NewProperties()
	keys := props.Keys()
	sort.Strings(keys)

	for _, key := range keys {
		value, _ := props.Get(key)
		sortedProps.Set(key, value)
		if comment, exists := props.comments[key]; exists {
			sortedProps.SetComment(key, comment)
		}
	}

	if err := sortedProps.SaveToFile(outputPath); err != nil {
		fmt.Fprintf(os.Stderr, "Error saving file: %v\n", err)
		os.Exit(1)
	}

	fmt.Printf("Sorted %d properties and saved to %s\n", len(keys), outputPath)
}

func mergeCommand(args []string) {
	if len(args) < 3 {
		fmt.Fprintf(os.Stderr, "Usage: props merge <file1> <file2> <output_file>\n")
		os.Exit(1)
	}

	file1 := args[0]
	file2 := args[1]
	outputFile := args[2]

	props1 := NewProperties()
	if err := props1.LoadFromFile(file1); err != nil {
		fmt.Fprintf(os.Stderr, "Error loading %s: %v\n", file1, err)
		os.Exit(1)
	}

	props2 := NewProperties()
	if err := props2.LoadFromFile(file2); err != nil {
		fmt.Fprintf(os.Stderr, "Error loading %s: %v\n", file2, err)
		os.Exit(1)
	}

	// Merge props2 into props1 (props2 takes precedence)
	for _, key := range props2.Keys() {
		value, _ := props2.Get(key)
		props1.Set(key, value)
		if comment, exists := props2.comments[key]; exists {
			props1.SetComment(key, comment)
		}
	}

	if err := props1.SaveToFile(outputFile); err != nil {
		fmt.Fprintf(os.Stderr, "Error saving merged file: %v\n", err)
		os.Exit(1)
	}

	fmt.Printf("Merged %s and %s into %s (%d total properties)\n", 
		file1, file2, outputFile, props1.Size())
}

func printUsage() {
	fmt.Printf("Props %s - Java properties file tool\n\n", version)
	fmt.Printf("Usage: props <command> [arguments]\n\n")
	fmt.Printf("Commands:\n")
	fmt.Printf("  get <key> <filepath>                 Get a property value\n")
	fmt.Printf("  set <key> <value> <filepath>         Set a property value\n")
	fmt.Printf("  delete <key> <filepath>              Delete a property\n")
	fmt.Printf("  list <filepath> [prefix]             List all properties (optionally filtered by prefix)\n")
	fmt.Printf("  sort <filepath> [output_filepath]    Sort properties alphabetically\n")
	fmt.Printf("  merge <file1> <file2> <output_file>  Merge two properties files\n")
	fmt.Printf("  version                              Show version\n")
	fmt.Printf("  help                                 Show this help\n")
	fmt.Printf("\nExamples:\n")
	fmt.Printf("  props get database.url config.properties\n")
	fmt.Printf("  props set database.url \"jdbc:mysql://localhost:3306/db\" config.properties\n")
	fmt.Printf("  props list config.properties\n")
	fmt.Printf("  props list config.properties database.\n")
	fmt.Printf("  props delete old.property config.properties\n")
	fmt.Printf("  props sort config.properties sorted.properties\n")
	fmt.Printf("  props merge base.properties override.properties final.properties\n")
}

func main() {
	if len(os.Args) < 2 {
		printUsage()
		os.Exit(1)
	}

	command := os.Args[1]
	args := os.Args[2:]

	switch command {
	case "get":
		getCommand(args)
	case "set":
		setCommand(args)
	case "delete", "del":
		deleteCommand(args)
	case "list", "ls":
		listCommand(args)
	case "sort":
		sortCommand(args)
	case "merge":
		mergeCommand(args)
	case "version", "v":
		fmt.Printf("Props version %s\n", version)
	case "help", "h", "--help", "-h":
		printUsage()
	default:
		fmt.Fprintf(os.Stderr, "Unknown command: %s\n\n", command)
		printUsage()
		os.Exit(1)
	}
}
