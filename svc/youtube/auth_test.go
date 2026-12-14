package youtube

import (
	"path/filepath"
	"testing"

	"github.com/bizshuk/vdl/pkg/config"
)

func TestResolveCredentialPathsDefaultToSecretsDir(t *testing.T) {
	t.Setenv(envClientSecretKey, "")
	t.Setenv(envTokenFileKey, "")
	dir, err := config.Dir()
	if err != nil {
		t.Fatal(err)
	}
	for name, resolve := range map[string]func(string) (string, error){
		defaultClientSecretName: ResolveClientSecretPath,
		defaultTokenName:        ResolveTokenPath,
	} {
		got, err := resolve("")
		if err != nil {
			t.Fatal(err)
		}
		if want := filepath.Join(dir, SECRETS_DIR, name); got != want {
			t.Errorf("default path = %q, want %q", got, want)
		}
	}
}
