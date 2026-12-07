package feature_test

import (
	"strings"
	"testing"

	"app/tests"
)

// TestTheLLMsTxtCommandTeachesTheProject checks the document an assistant
// reads: it names the version it came from, how to run and update the miner,
// and the routes the server actually registers.
func TestTheLLMsTxtCommandTeachesTheProject(t *testing.T) {
	client := tests.New(t)

	output := client.Command("llmstxt").AssertSuccessful().Stdout

	for _, want := range []string{
		"# TDM Go",
		"## Run it",
		"## Update it",
		"## API",
		"./tdmgo serve",
		"pm2 restart tdmgo",
		"GET /api/status",
		"POST /api/tokens",
		"storage/app.key",
		"https://github.com/jerryshell/tdmgo/releases",
	} {
		if !strings.Contains(output, want) {
			t.Errorf("the document does not mention %q", want)
		}
	}
}
