package main

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// Roda o script do job em uma pasta de teste sem chamar serviços do aparelho.
func TestEntradaAutomaticaRespeitaBloqueio(t *testing.T) {
	data, err := os.ReadFile("../kindle/extensions/flipkin-reader/flipkin-reader.conf")
	if err != nil {
		t.Fatal(err)
	}
	_, body, ok := strings.Cut(string(data), "\nscript\n")
	body, _, end := strings.Cut(body, "\nend script")
	if !ok || !end {
		t.Fatal("job sem script")
	}
	for _, tc := range []struct {
		name                        string
		early, locked, late, launch bool
	}{
		{"normal", false, false, false, true},
		{"antecipada", true, false, false, true},
		{"bloqueio", false, true, false, false},
		{"bloqueio antecipado", true, true, false, false},
		{"bloqueio durante espera", false, false, true, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			flag := filepath.Join(dir, "protecao")
			write := func(name, contents string) {
				t.Helper()
				if err := os.WriteFile(filepath.Join(dir, name), []byte(contents), 0700); err != nil {
					t.Fatal(err)
				}
			}
			write("automatico", "")
			write("leitor", "")
			write("iniciar.sh", `touch "$2/abriu"`)
			if tc.locked {
				write("protecao", "")
			}
			if tc.early {
				write("abertura-antecipada", "")
			}
			script := strings.NewReplacer("/mnt/us/extensions/flipkin-reader", dir, "/var/local/system/userpasswdenabled", flag, "/var/local/system", dir, "/tmp/flipkin-reader-", dir+"/job-").Replace(body)
			script = strings.ReplaceAll(script, "lipc-wait-event", "esperar")
			prelude := `status() { echo 'kppmainapp start/running'; }
pidof() { :; }
timeout() { :; }
sleep() { :; }
esperar() { :; }
`
			if tc.late {
				prelude += "esperar() { touch '" + flag + "'; }\n"
			}
			ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
			defer cancel()
			cmd := exec.CommandContext(ctx, "/bin/sh", "-c", prelude+script)
			cmd.Env = append(os.Environ(), "PATH=/usr/bin:/bin")
			if err := cmd.Run(); err != nil {
				log, _ := os.ReadFile(filepath.Join(dir, "job-boot.log"))
				t.Log(string(log))
				t.Fatal(err)
			}
			_, err := os.Stat(filepath.Join(dir, "abriu"))
			if err != nil && !os.IsNotExist(err) {
				t.Fatal(err)
			}
			if (err == nil) != tc.launch {
				t.Fatalf("iniciou=%t, esperado=%t", err == nil, tc.launch)
			}
		})
	}
}

// Isola a saída de "ativar" sem montar o sistema nem chamar o Upstart.
func TestEntradaAutomaticaAvisoAoAtivar(t *testing.T) {
	const base = "../kindle/extensions/flipkin-reader/"
	data, err := os.ReadFile(base + "configurar-entrada.sh")
	if err != nil {
		t.Fatal(err)
	}
	job, err := os.ReadFile(base + "flipkin-reader.conf")
	if err != nil {
		t.Fatal(err)
	}
	setup, _, ok := strings.Cut(string(data), "job=flipkin-reader.conf")
	_, notice, start := strings.Cut(string(data), "        touch automatico\n        sync\n")
	notice, _, end := strings.Cut(notice, "        initctl reload-configuration")
	if !ok || !start || !end {
		t.Fatal("bloco de aviso da ativação ausente")
	}
	for _, tc := range []struct {
		name, want                                string
		locked, brokenLink, unavailable, override bool
	}{
		{name: "sem senha", want: "Entrada automática habilitada"},
		{name: "com senha", locked: true, want: "senha"},
		{name: "link quebrado", brokenLink: true, want: "senha"},
		{name: "sistema indisponível", unavailable: true, want: "verificar"},
		{name: "exceção explícita", locked: true, override: true, want: "Entrada automática habilitada"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			system := filepath.Join(dir, "system")
			if !tc.unavailable {
				if err := os.Mkdir(system, 0700); err != nil {
					t.Fatal(err)
				}
			}
			marker := filepath.Join(system, "userpasswdenabled")
			if tc.brokenLink {
				if err := os.Symlink("ausente", marker); err != nil {
					t.Fatal(err)
				}
			} else if tc.locked {
				if err := os.WriteFile(marker, nil, 0600); err != nil {
					t.Fatal(err)
				}
			}
			config := string(job)
			if tc.override {
				config = strings.Replace(config, "FLIPKIN_AUTOMATICO_COM_SENHA=0", "FLIPKIN_AUTOMATICO_COM_SENHA=1", 1)
			}
			if err := os.WriteFile(filepath.Join(dir, "flipkin-reader.conf"), []byte(config), 0600); err != nil {
				t.Fatal(err)
			}
			script := setup + "destino=flipkin-reader.conf\n" + strings.ReplaceAll(notice, "/var/local/system", "./system")
			cmd := exec.Command("/bin/sh", "-c", script, filepath.Join(dir, "ativar"))
			output, err := cmd.CombinedOutput()
			if err != nil {
				t.Fatalf("aviso: %v (%s)", err, output)
			}
			log, err := os.ReadFile(filepath.Join(dir, "entrada-automatica.log"))
			if err != nil {
				t.Fatal(err)
			}
			msg := string(log)
			if !strings.Contains(msg, tc.want) || msg != string(output) ||
				(tc.want == "senha" && (!strings.Contains(msg, "não abrirá") || strings.Contains(msg, "habilitada"))) {
				t.Fatalf("aviso inesperado no log %q ou no comando %q", msg, output)
			}
		})
	}
}

// Exercita somente a seleção de revisões. Não executa a rotina de instalação.
func TestEntradaAutomaticaRevisoesConhecidas(t *testing.T) {
	data, err := os.ReadFile("../kindle/extensions/flipkin-reader/configurar-entrada.sh")
	if err != nil {
		t.Fatal(err)
	}
	_, body, ok := strings.Cut(string(data), `case "$(cksum < "$destino")" in`)
	body, _, end := strings.Cut(body, "esac")
	if !ok || !end {
		t.Fatal("lista de revisões ausente")
	}
	for _, tc := range []struct {
		sum    string
		accept bool
	}{
		{"395439865 2800", true}, {"4197131068 644", true},
		{"395439866 2800", false}, {"395439865 2799", false},
	} {
		cmd := exec.Command("/bin/sh", "-c", `case "$1" in `+body+"esac", "revisao", tc.sum)
		if err := cmd.Run(); (err == nil) != tc.accept {
			t.Errorf("revisão %q, aceita=%t: %v", tc.sum, tc.accept, err)
		}
	}
}
