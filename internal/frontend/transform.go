package frontend

import (
	"fmt"
	"strings"

	"github.com/evanw/esbuild/pkg/api"
)

// Transform lowers one TypeScript source file to ESM JavaScript in memory.
func Transform(filename string, source []byte) ([]byte, error) {
	result := api.Transform(string(source), api.TransformOptions{
		Loader:      api.LoaderTS,
		Sourcefile:  filename,
		Target:      api.ES2015,
		Platform:    api.PlatformNeutral,
		Format:      api.FormatESModule,
		TreeShaking: api.TreeShakingFalse,
		TsconfigRaw: `{"compilerOptions":{"verbatimModuleSyntax":true}}`,
		Supported: map[string]bool{
			"async-await":     true,
			"top-level-await": true,
			"dynamic-import":  true,
		},
		LogLevel: api.LogLevelSilent,
	})

	if len(result.Errors) > 0 {
		return nil, fmt.Errorf("typescript transform failed: %s", formatMessages(filename, result.Errors))
	}

	return result.Code, nil
}

func formatMessages(filename string, messages []api.Message) string {
	parts := make([]string, 0, len(messages))
	for _, message := range messages {
		if message.Location == nil {
			parts = append(parts, message.Text)
			continue
		}

		file := message.Location.File
		if file == "" {
			file = filename
		}
		parts = append(parts, fmt.Sprintf(
			"%s:%d:%d: %s",
			file,
			message.Location.Line,
			message.Location.Column+1,
			message.Text,
		))
	}
	return strings.Join(parts, "; ")
}
