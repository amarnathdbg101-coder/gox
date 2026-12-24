package envx

import (
	"bytes"
	"encoding/json"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestParseEdgeCases(t *testing.T) {
	input := "\xef\xbb\xbf" + // UTF-8 BOM
		"# Full line comment\r\n" +
		"\r\n" +
		"export PORT=8080 # inline comment\r\n" +
		"DB_DSN=postgres://user:p@ss@localhost:5432/app?sslmode=disable&timeout=5\n" +
		"HASH_IN_VAL=abc#123\n" +
		"SINGLE='hello # world\\nliteral'\n" +
		"DOUBLE=\"line1\\nline2\\t\\\"quoted\\\"\" # comment after quote\n" +
		"MULTILINE=\"-----BEGIN KEY-----\n" +
		"abc123\n" +
		"-----END KEY-----\"\n"

	got, err := Parse(strings.NewReader(input))
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}

	checks := map[string]string{
		"PORT":        "8080",
		"DB_DSN":      "postgres://user:p@ss@localhost:5432/app?sslmode=disable&timeout=5",
		"HASH_IN_VAL": "abc#123",
		"SINGLE":      "hello # world\\nliteral",
		"DOUBLE":      "line1\nline2\t\"quoted\"",
		"MULTILINE":   "-----BEGIN KEY-----\nabc123\n-----END KEY-----",
	}

	for k, want := range checks {
		if got[k] != want {
			t.Errorf("key %s: got %q, want %q", k, got[k], want)
		}
	}
}

func TestTypedSlicesAndMapBinding(t *testing.T) {
	t.Setenv("TEST_INTS", "1, 2, 3, 4")
	t.Setenv("TEST_BOOLS", "true, false, true")
	t.Setenv("TEST_COLONS", "a:1; b:2; c:3")
	t.Setenv("TEST_MAP", "k1:v1, k2:v2")

	ints := Get[[]int]("TEST_INTS", nil)
	if len(ints) != 4 || ints[0] != 1 || ints[3] != 4 {
		t.Fatalf("Get[[]int] failed: %v", ints)
	}

	bools := Get[[]bool]("TEST_BOOLS", nil)
	if len(bools) != 3 || !bools[0] || bools[1] || !bools[2] {
		t.Fatalf("Get[[]bool] failed: %v", bools)
	}

	type Config struct {
		Colons []string          `env:"TEST_COLONS" envDivider:";"`
		MapVal map[string]string `env:"TEST_MAP"`
	}

	var cfg Config
	if err := Load(&cfg); err != nil {
		t.Fatalf("Load with envDivider and map failed: %v", err)
	}

	if len(cfg.Colons) != 3 || cfg.Colons[0] != "a:1" {
		t.Fatalf("unexpected envDivider result: %v", cfg.Colons)
	}
	if len(cfg.MapVal) != 2 || cfg.MapVal["k1"] != "v1" || cfg.MapVal["k2"] != "v2" {
		t.Fatalf("unexpected map result: %v", cfg.MapVal)
	}
}

func TestSecretUnmarshal(t *testing.T) {
	type item struct {
		Pass Secret `json:"pass"`
	}
	var got item
	if err := json.Unmarshal([]byte(`{"pass": "my-secret-123"}`), &got); err != nil {
		t.Fatalf("UnmarshalJSON failed: %v", err)
	}
	if got.Pass.Reveal() != "my-secret-123" {
		t.Fatalf("Secret UnmarshalJSON failed: got=%q", got.Pass.Reveal())
	}
}

func TestSecretRedaction(t *testing.T) {
	raw := "super-secret-jwt-key-123"
	sec := NewSecret(raw)

	if sec.Reveal() != raw {
		t.Fatalf("Reveal() = %q, want %q", sec.Reveal(), raw)
	}

	// fmt.Sprintf (%v, %+v, %#v) me leak nahi hona chahiye
	for _, formatted := range []string{
		fmt.Sprintf("%v", sec),
		fmt.Sprintf("%#v", sec),
	} {
		if strings.Contains(formatted, raw) {
			t.Errorf("fmt output leaked secret: %s", formatted)
		}
	}

	// JSON me leak nahi hona chahiye
	payload := struct {
		APIKey Secret `json:"api_key"`
	}{APIKey: sec}
	b, err := json.Marshal(payload)
	if err != nil {
		t.Fatalf("json.Marshal failed: %v", err)
	}
	if strings.Contains(string(b), raw) || !strings.Contains(string(b), "[REDACTED]") {
		t.Errorf("json output unexpected: %s", string(b))
	}

	// slog me leak nahi hona chahiye
	var logBuf bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&logBuf, nil))
	logger.Info("startup", "secret", sec)
	if strings.Contains(logBuf.String(), raw) || !strings.Contains(logBuf.String(), "[REDACTED]") {
		t.Errorf("slog output leaked secret: %s", logBuf.String())
	}
}

func TestGenericsGetAndMust(t *testing.T) {
	t.Setenv("TEST_PORT", "9090")
	t.Setenv("TEST_DEBUG", "true")
	t.Setenv("TEST_TIMEOUT", "15s")
	t.Setenv("TEST_HOSTS", "localhost, 127.0.0.1 , example.com")
	t.Setenv("TEST_SECRET", "my-token")

	if got := Get("TEST_PORT", 3000); got != 9090 {
		t.Errorf("Get int = %d, want 9090", got)
	}
	if got := Get("MISSING_PORT", 3000); got != 3000 {
		t.Errorf("Get fallback = %d, want 3000", got)
	}
	if got := Get("TEST_DEBUG", false); !got {
		t.Errorf("Get bool = %v, want true", got)
	}
	if got := Get("TEST_TIMEOUT", time.Second); got != 15*time.Second {
		t.Errorf("Get duration = %v, want 15s", got)
	}
	hosts := Get[[]string]("TEST_HOSTS", nil)
	if len(hosts) != 3 || hosts[1] != "127.0.0.1" {
		t.Errorf("Get []string = %v", hosts)
	}
	if sec := Must[Secret]("TEST_SECRET"); sec.Reveal() != "my-token" {
		t.Errorf("Must Secret = %q", sec.Reveal())
	}

	defer func() {
		if r := recover(); r == nil {
			t.Errorf("expected Must to panic on missing key")
		}
	}()
	_ = Must[string]("DEFINITELY_MISSING_KEY")
}

func TestLoadPrecedenceAndStructBinding(t *testing.T) {
	dir := t.TempDir()
	envPath := filepath.Join(dir, ".env")
	content := "PORT=8080\nDB_HOST=from-file\nDB_PASS=file-secret\nTIMEOUT=5s\n"
	if err := os.WriteFile(envPath, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}

	// OS env pehle se set hai -> OS env jeetna chahiye (default precedence)
	t.Setenv("PORT", "9999")
	t.Setenv("DB_HOST", "")
	t.Setenv("DB_PASS", "")
	t.Setenv("TIMEOUT", "")
	// Unset taaki .env se aaye
	_ = os.Unsetenv("DB_HOST")
	_ = os.Unsetenv("DB_PASS")
	_ = os.Unsetenv("TIMEOUT")

	type DBConfig struct {
		Host string `env:"HOST,required"`
		Pass Secret `env:"PASS,required"`
	}
	type AppConfig struct {
		Port    int           `env:"PORT" default:"3000"`
		Timeout time.Duration `env:"TIMEOUT" default:"2s"`
		Debug   bool          `env:"DEBUG" default:"true"`
		DB      DBConfig      `envPrefix:"DB_"`
	}

	var cfg AppConfig
	if err := Load(&cfg, WithFile(envPath)); err != nil {
		t.Fatalf("Load failed: %v", err)
	}

	if cfg.Port != 9999 {
		t.Errorf("expected OS env priority PORT=9999, got %d", cfg.Port)
	}
	if cfg.DB.Host != "from-file" || cfg.DB.Pass.Reveal() != "file-secret" {
		t.Errorf("unexpected DB config: %+v", cfg.DB)
	}
	if cfg.Timeout != 5*time.Second || !cfg.Debug {
		t.Errorf("unexpected Timeout/Debug: %v / %v", cfg.Timeout, cfg.Debug)
	}

	// WithOverload() test: ab .env OS env ko overwrite karega
	var overloaded AppConfig
	if err := Load(&overloaded, WithFile(envPath), WithOverload()); err != nil {
		t.Fatalf("Overload failed: %v", err)
	}
	if overloaded.Port != 8080 {
		t.Errorf("expected overloaded PORT=8080, got %d", overloaded.Port)
	}
}

func TestFailFastMultiError(t *testing.T) {
	type BadConfig struct {
		RequiredKey string `env:"REQ_MISSING_KEY" required:"true"`
		BadPort     int    `env:"BAD_PORT_VAL"`
	}
	t.Setenv("BAD_PORT_VAL", "not-a-number")

	var cfg BadConfig
	err := Load(&cfg, WithFile("non_existent_optional.env"))
	if err == nil {
		t.Fatal("expected validation error, got nil")
	}
	msg := err.Error()
	if !strings.Contains(msg, "REQ_MISSING_KEY") || !strings.Contains(msg, "BAD_PORT_VAL") {
		t.Errorf("expected both errors in fail-fast report, got:\n%s", msg)
	}
}

func TestAuditRegressions(t *testing.T) {
	// 1. Multi-file override: .env.local should override .env, while OS env beats both.
	dir := t.TempDir()
	baseEnv := filepath.Join(dir, ".env")
	localEnv := filepath.Join(dir, ".env.local")
	if err := os.WriteFile(baseEnv, []byte("APP_PORT=8080\nOS_WIN=from-base\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(localEnv, []byte("APP_PORT=9090\nOS_WIN=from-local\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	t.Setenv("OS_WIN", "from-os")
	_ = os.Unsetenv("APP_PORT")

	type Mode string
	type Cfg struct {
		Port uint16 `env:"APP_PORT"`
		Win  Mode   `env:"OS_WIN"`
	}
	var cfg Cfg
	if err := Load(&cfg, WithFile(baseEnv, localEnv)); err != nil {
		t.Fatalf("Load multi-file failed: %v", err)
	}
	if cfg.Port != 9090 {
		t.Errorf("expected .env.local to override .env (9090), got %d", cfg.Port)
	}
	if cfg.Win != "from-os" {
		t.Errorf("expected OS env to beat both files (from-os), got %q", cfg.Win)
	}

	// 2. Defined type with Generics Get[Mode]
	if got := Get[Mode]("OS_WIN", "dev"); got != "from-os" {
		t.Errorf("Get[Mode] = %q, want from-os", got)
	}

	// 3. Multiline quoted trailing spaces preserved
	parsed, err := Parse(strings.NewReader("MSG=\"hello   \nworld\""))
	if err != nil {
		t.Fatalf("Parse multiline failed: %v", err)
	}
	if parsed["MSG"] != "hello   \nworld" {
		t.Errorf("expected trailing spaces preserved, got %q", parsed["MSG"])
	}

	// 4. export\tKEY and uint16 Get consistency + ParseFile without mutating OS env
	t.Setenv("U16_PORT", "65535")
	if p := Get[uint16]("U16_PORT", 80); p != 65535 {
		t.Errorf("Get[uint16] = %d, want 65535", p)
	}
	tabParsed, err := Parse(strings.NewReader("export\tTAB_KEY=\"hi  \nthere\""))
	if err != nil || tabParsed["TAB_KEY"] != "hi  \nthere" {
		t.Errorf("export tab parse failed: %v, %q", err, tabParsed["TAB_KEY"])
	}
	fileMap, err := ParseFile(baseEnv)
	if err != nil || fileMap["APP_PORT"] != "8080" {
		t.Errorf("ParseFile failed: %v, %v", err, fileMap)
	}
}

func BenchmarkParse(b *testing.B) {
	sample := strings.Repeat("PORT=8080\nHOST=localhost\nDB_DSN=postgres://u:p@h/db\n", 10)
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_, err := Parse(strings.NewReader(sample))
		if err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkGetInt(b *testing.B) {
	b.Setenv("BENCH_PORT", "8080")
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		if v := Get("BENCH_PORT", 3000); v != 8080 {
			b.Fatalf("unexpected %d", v)
		}
	}
}

func TestParseFilesAndBindMapPure(t *testing.T) {
	dir := t.TempDir()
	base := filepath.Join(dir, ".env")
	local := filepath.Join(dir, ".env.local")
	if err := os.WriteFile(base, []byte("PORT=8080\nHOST=localhost\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(local, []byte("PORT=9090\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	const sentinelKey = "ENVX_PURE_SENTINEL_KEY"
	if err := os.WriteFile(local, []byte("PORT=9090\n"+sentinelKey+"=from-file\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	merged, err := ParseFiles(WithFile(base, local))
	if err != nil {
		t.Fatalf("ParseFiles() error = %v", err)
	}
	if merged["PORT"] != "9090" || merged["HOST"] != "localhost" {
		t.Fatalf("unexpected merged map: %+v", merged)
	}
	// Verify global OS env was NOT mutated.
	if _, exists := os.LookupEnv(sentinelKey); exists {
		t.Fatalf("ParseFiles mutated global OS env for %s", sentinelKey)
	}

	type pureCfg struct {
		Port uint16 `env:"PORT"`
		Host string `env:"HOST"`
	}
	var cfg pureCfg
	if err := BindMap(&cfg, merged); err != nil {
		t.Fatalf("BindMap() error = %v", err)
	}
	if cfg.Port != 9090 || cfg.Host != "localhost" {
		t.Fatalf("unexpected BindMap result: %+v", cfg)
	}
}
