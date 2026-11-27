# Monitor de Servidores Linux: Plano de Implementação

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Um painel web na rede local que mostra a situação e o histórico de servidores Linux, alimentado por um agente instalado em cada um.

**Architecture:** `ncc-agent` lê `/proc` e envia uma amostra JSON por HTTP a cada 10 s. `ncc-panel` autentica cada agente por código, grava em SQLite, resume o histórico e serve a API, a interface, o instalador e os binários do agente, tudo embutido em um único binário.

**Tech Stack:** Go 1.27, `modernc.org/sqlite`, `golang.org/x/crypto/bcrypt`, `golang.org/x/term`, HTML/CSS/JS sem framework, uPlot 1.6.32 embutido, systemd.

**Spec:** [docs/superpowers/specs/2026-11-27-monitor-servidores-design.md](../specs/2026-11-27-monitor-servidores-design.md)

## Global Constraints

- Módulo Go `ncc`; `CGO_ENABLED=0`; alvos `linux/amd64` e `linux/arm64`.
- A máquina de desenvolvimento não tem Go. O `Makefile` usa o `go` local se existir; senão, a imagem Docker `golang:1.27`.
- Envio a cada 10 s; offline com 30 s ou mais sem dados.
- Histórico: amostras brutas por 24 h; resumos de 5 min (média e máximo) por 30 dias.
- Períodos: `1h`, `6h`, `24h`, `7d`, `30d`.
- Destaque visual a partir de 90% em CPU, RAM ou disco.
- Porta padrão 8080; dados do painel em `/var/lib/ncc-panel`.
- Sessão de 7 dias. Até 100 servidores.
- Nada depende de internet em execução (sem CDN, sem fontes externas).
- O painel nunca guarda senha ou chave de servidor; o agente não escuta porta nenhuma e não roda como root.
- Códigos de agente: 32 bytes aleatórios em hexadecimal; o banco guarda só o SHA-256.
- Textos visíveis ao usuário em português do Brasil. Identificadores no código em inglês.

## Review Focus

1. Uma partição falha na leitura: as demais métricas e partições continuam sendo enviadas (Task 3).
2. Contadores de CPU ou rede voltam atrás (reinício, interface recriada): a métrica é omitida na amostra, sem pico nem número negativo (Task 2).
3. `set-password` executado como root direto: recusa com instrução, em vez de criar arquivos que o serviço não consegue abrir (Task 7).
4. Cabeçalho `Host` malicioso: nunca entra no comando nem no script de instalação (Task 9).
5. Painel parado por horas: ao voltar, resume os períodos pendentes antes de apagar as amostras brutas (Task 6).

## Estrutura de arquivos

```
Makefile, go.mod, .gitignore, README.md
cmd/ncc-agent/main.go          cmd/ncc-panel/main.go
internal/proto/                formato da amostra e validação
internal/collect/              leitura das métricas
internal/agent/                envio e ciclo do agente
internal/store/                SQLite: servidores, amostras, histórico, senha, sessões
internal/web/                  HTTP: ingestão, login, API, instalador
internal/web/static/           interface
internal/web/assets/           install.sh e unidade systemd do agente
internal/web/dist/             binários do agente gerados pelo build (só .gitkeep no git)
deploy/install-panel.sh
test/e2e/                      teste com os dois binários
test/systemd/                  teste de instalação em contêiner
```

---

### Task 1: Base do projeto e formato da amostra

**Files:** Create: `go.mod`, `Makefile`, `.gitignore`, `internal/proto/proto.go`, `internal/proto/proto_test.go`, `internal/web/dist/.gitkeep`

**Interfaces — Produces** (pacote `proto`; campos `nil` significam "não coletado"):

```go
const Interval = 10 * time.Second
const MaxBodyBytes = 64 << 10
const MaxDisks, MaxServices, MaxStringLen = 64, 200, 256

type Sample struct {
    CPUPercent     *float64  `json:"cpu_percent,omitempty"`
    Load           *Load     `json:"load,omitempty"`
    Memory         *Memory   `json:"memory,omitempty"`
    Disks          []Disk    `json:"disks,omitempty"`
    Net            *Net      `json:"net,omitempty"`
    System         *System   `json:"system,omitempty"`
    FailedServices *[]string `json:"failed_services,omitempty"` // lista vazia = nenhum com falha
}
type Load struct{ Load1, Load5, Load15 float64; Cores int }
type Memory struct{ Used, Total, SwapUsed, SwapTotal uint64 } // bytes
type Disk struct{ Mount string; Used, Total uint64 }          // bytes
type Net struct{ RxBps, TxBps float64 }
type System struct{ Hostname, IP, Distro, Kernel string; UptimeSeconds uint64 }
func (s *Sample) Validate() error
```

Todas as structs com tags JSON em `snake_case`.

- [ ] **Step 1:** `git init -b main`; criar `.gitignore` (`bin/`, `.cache/`, `internal/web/dist/*`, `!internal/web/dist/.gitkeep`); commitar os documentos em `docs/`.
- [ ] **Step 2:** Criar `Makefile` com os alvos `test` (`$(GO) test ./...`), `vet`, `build` (agente para as duas arquiteturas em `internal/web/dist/ncc-agent-linux-{amd64,arm64}`, depois `bin/ncc-panel`) e `e2e` (`$(GO) test -tags e2e ./test/e2e/ -v`, dependendo de `build`). O `GO` em Docker roda com `-u` do usuário atual, `HOME=/tmp`, `GOCACHE` e `GOMODCACHE` em `.cache/`, repassando `GOOS`, `GOARCH` e `CGO_ENABLED`.
- [ ] **Step 3:** Teste `TestValidate` (tabela). Aceita: `Sample{}` e uma amostra completa. Rejeita: CPU `-1`, `101`, `NaN`; `Used > Total` em memória, swap ou disco; `Net` negativo ou infinito; 65 discos; 201 serviços; texto com 257 caracteres; montagem vazia ou repetida.
- [ ] **Step 4:** `make test` → FAIL (`Validate` indefinido).
- [ ] **Step 5:** Implementar `proto.go`. `make test` → PASS.
- [ ] **Step 6:** Commit `chore: base do projeto e formato da amostra`.

### Task 2: Leitura de CPU, memória, carga e rede

**Files:** Create: `internal/collect/{cpu,mem,load,net}.go` e `_test.go` correspondentes, `internal/collect/testdata/`

**Interfaces — Produces:**

```go
type CPUTimes struct{ Total, Idle uint64 }
func ParseStat(r io.Reader) (t CPUTimes, cores int, err error)
func CPUPercent(prev, cur CPUTimes) (float64, bool)
func ParseMeminfo(r io.Reader) (proto.Memory, error)
func ParseLoadavg(r io.Reader) (l1, l5, l15 float64, err error)
type NetCounters struct{ Rx, Tx uint64 }
func ParseNetDev(r io.Reader) (map[string]NetCounters, error)
func SelectInterfaces(names []string, isPhysical func(string) bool) []string
func Rate(prev, cur map[string]NetCounters, elapsed time.Duration) (proto.Net, bool)
```

Regras:
- `Total` soma de `user` a `steal` (sem `guest`); `Idle` = `idle` + `iowait`. `cores` = linhas `cpuN`.
- `CPUPercent` devolve `false` se o total não avançou ou algum contador diminuiu.
- Memória: `Used = MemTotal - MemAvailable`; `SwapUsed = SwapTotal - SwapFree`; kB × 1024. Sem `MemAvailable` é erro.
- `SelectInterfaces`: se houver interfaces físicas, só elas. Senão, todas menos `lo` e os prefixos `veth`, `docker`, `br-`, `virbr`, `vnet`, `cni`, `flannel`, `cali`, `tun`, `tap`, `wg`, `tailscale`, `zt`.
- `Rate` soma as interfaces presentes nas duas leituras; devolve `false` se `elapsed <= 0`, se não houver interface em comum ou se algum contador diminuiu.

- [ ] **Step 1:** Testes com arquivos em `testdata/` e valores calculados à mão. Casos obrigatórios: `TestCPUPercent` (prev `{1000,800}`, cur `{2000,1550}` → `25`; contador menor → `false`; iguais → `false`); `TestParseMeminfo` (`MemTotal 16000 kB`, `MemAvailable 4000 kB` → usado `12000*1024`; swap zero); `TestSelectInterfaces` (com físicas `eth0` entre `lo`, `docker0`, `bond0` → só `eth0`; sem físicas, `ens3` e `veth1` → só `ens3`); `TestRate` (diferença de 10000 bytes em 10 s → `1000`; reinício → `false`); entrada truncada em cada parser → erro, sem pânico.
- [ ] **Step 2:** `make test` → FAIL.
- [ ] **Step 3:** Implementar. `make test` → PASS.
- [ ] **Step 4:** Commit `feat: leitura de cpu, memória, carga e rede`.

### Task 3: Discos, sistema, serviços e coleta completa

**Files:** Create: `internal/collect/{disk,system,services,collect}.go` e testes

**Interfaces:**
- Consumes: Task 2 e `proto`.
- Produces:

```go
type Mount struct{ Device, Point, FSType string }
func ParseMounts(r io.Reader) ([]Mount, error)
func ParseOSRelease(r io.Reader) string            // PRETTY_NAME
func ParseFailedUnits(r io.Reader) []string
type Collector struct {
    Root        string // "/" em produção
    Statfs      func(path string) (used, avail uint64, err error)
    FailedUnits func(ctx context.Context) ([]string, error)
    LocalIP     func() (string, error)
    Now         func() time.Time
}
func New(panelURL string) *Collector
func (c *Collector) Collect(ctx context.Context) (proto.Sample, []error)
```

Regras:
- Só os sistemas de arquivos `ext2 ext3 ext4 xfs btrfs zfs f2fs jfs reiserfs vfat exfat ntfs ntfs3 fuseblk`. Compartilhamentos de rede ficam fora (podem travar a leitura). Um ponto de montagem por dispositivo (o primeiro). Decodificar escapes octais como `\040`.
- `Disk.Used` = (blocos − livres) × tamanho; `Disk.Total` = usado + disponível, para o percentual bater com o `df`.
- Serviços: `systemctl list-units --type=service --state=failed --no-legend --plain --no-pager`, limite de 5 s, primeira coluna.
- `LocalIP`: endereço local de uma conexão UDP com o host do painel.
- Hostname e kernel de `proc/sys/kernel/`; físico = existe `sys/class/net/<if>/device`. Tudo relativo a `Root`.
- A primeira coleta não tem CPU nem rede (guarda a referência). Cada falha vira um item em `[]error` e deixa só aquele campo vazio.
- Cortar listas e textos nos limites de `proto`, para a amostra sempre passar em `Validate`.

- [ ] **Step 1:** Testes com uma árvore falsa em `testdata/root/`: `TestParseMounts` (ignora `tmpfs`, `overlay`, `squashfs`, `nfs`; um só por dispositivo; `/mnt/meu\040disco` → `/mnt/meu disco`); `TestCollectTwice` (segunda coleta com CPU e rede, `Validate() == nil`); `TestCollectPartialFailure` (`Statfs` falha em uma de duas montagens e `FailedUnits` falha → a outra montagem, CPU e memória presentes, `FailedServices == nil`, 2 erros); `TestNoFailedServices` (lista vazia, não `nil`).
- [ ] **Step 2:** `make test` → FAIL.
- [ ] **Step 3:** Implementar (`syscall.Statfs`). `make test` → PASS.
- [ ] **Step 4:** Commit `feat: coleta completa de métricas`.

### Task 4: Envio e programa do agente

**Files:** Create: `internal/agent/{config,agent}.go` e testes, `cmd/ncc-agent/main.go`

**Interfaces:**
- Consumes: `collect.New`, `(*Collector).Collect`, `proto.Sample`.
- Produces: `LoadConfig(getenv func(string) string) (Config, error)` com `Config{PanelURL, Token string}` das variáveis `NCC_PANEL_URL` e `NCC_TOKEN`; `Send(ctx, client *http.Client, cfg Config, s proto.Sample) error`; `Run(ctx, cfg, collect func(context.Context) (proto.Sample, []error), interval time.Duration, logf func(string, ...any)) error`. Protocolo: `POST {PanelURL}/api/v1/metrics`, `Authorization: Bearer <token>`, JSON, sucesso = 204.

Regras: `Run` faz uma coleta de referência, espera 1 s, envia e segue a cada `interval`. Cliente com limite de 8 s, sem seguir redirecionamentos. Falha: descarta a amostra, sem fila. Registra no log só quando a situação muda (falhou, mensagem diferente, voltou). 401 é registrado como "código recusado pelo painel" e as tentativas continuam.

- [ ] **Step 1:** Testes com `httptest`: `TestSend` (caminho, cabeçalho, corpo; 401 e 500 → erro); `TestRunSurvivesOutage` (servidor responde 500 três vezes e depois 204: `Run` continua, 1 log de falha e 1 de recuperação); `TestLoadConfig` (faltando variável ou URL sem `http://` → erro).
- [ ] **Step 2:** `make test` → FAIL.
- [ ] **Step 3:** Implementar; `main` trata `SIGTERM`/`SIGINT`. `make test` e `make vet` → PASS.
- [ ] **Step 4:** Commit `feat: agente envia métricas ao painel`.

### Task 5: Banco: servidores e códigos

**Files:** Create: `internal/store/{store,servers}.go` e testes

**Interfaces — Produces:**

```go
func Open(path string) (*Store, error)  // cria o esquema; WAL, busy_timeout 5s, foreign_keys
func (s *Store) Close() error
type Server struct{ ID int64; Name string; CreatedAt time.Time; LastSeen *time.Time; Latest *proto.Sample }
var ErrNotFound, ErrNameTaken, ErrInvalidName, ErrBadToken error
func (s *Store) CreateServer(name string, now time.Time) (Server, string /*token*/, error)
func (s *Store) ListServers() ([]Server, error)
func (s *Store) GetServer(id int64) (Server, error)
func (s *Store) RenameServer(id int64, name string) error
func (s *Store) RotateToken(id int64) (string, error)
func (s *Store) DeleteServer(id int64) error
func (s *Store) ServerIDByToken(token string) (int64, error)
```

Nome: sem espaços nas pontas, 1 a 64 caracteres, sem caracteres de controle, único sem diferenciar maiúsculas (inclusive acentuadas).

- [ ] **Step 1:** Testes em arquivo temporário: criar e achar pelo código; o código tem 64 caracteres hexadecimais e não aparece no arquivo do banco; `"Web"` e `" web "` → `ErrNameTaken`; `"Álvaro"` e `"álvaro"` → `ErrNameTaken`; vazio e 65 caracteres → `ErrInvalidName`; após `RotateToken` o antigo dá `ErrBadToken`; após `DeleteServer`, idem e `ErrNotFound`; reabrir preserva os dados.
- [ ] **Step 2:** `make test` → FAIL.
- [ ] **Step 3:** Implementar. `make test` → PASS.
- [ ] **Step 4:** Commit `feat: cadastro de servidores`.

### Task 6: Banco: amostras e histórico

**Files:** Create: `internal/store/{samples,history}.go` e testes

**Interfaces:**
- Consumes: Task 5.
- Produces:

```go
func (s *Store) AddSample(id int64, at time.Time, sample proto.Sample) error // atualiza LastSeen e Latest
func (s *Store) Maintain(now time.Time) error // resume e depois apaga, em uma transação
type Series struct {
    T                      []int64               `json:"t"`     // segundos Unix
    CPU, Mem, Swap, Rx, Tx []*float64            // tags cpu, mem, swap, rx, tx
    Disks                  map[string][]*float64 `json:"disks"`
}
var ErrBadRange error
func (s *Store) History(id int64, rng string, now time.Time) (Series, error)
```

Regras:
- CPU, memória, swap e disco em percentual; rede em bytes/s. Swap total zero → `null`.
- `Maintain` resume cada bloco de 5 min já encerrado que ainda não tenha resumo (não recalcula os existentes), depois apaga brutas com mais de 24 h e resumos com mais de 30 dias.
- Passo por período: `1h` 10 s, `6h` 60 s, `24h` 300 s (das brutas); `7d` 900 s, `30d` 3600 s (dos resumos). A grade é regular, alinhada ao passo; intervalo sem dados é `null` (o buraco do gráfico).
- Os gráficos usam a média; o máximo fica guardado.

- [ ] **Step 1:** Testes: `TestHistoryGap` (amostras com falha de 5 min no meio → `null` nesses pontos, grade regular); `TestRollupAverageAndMax` (CPU 10, 20, 60 no mesmo bloco → média 30, máximo 60); `TestMaintainAfterDowntime` (amostras de 30 h atrás, uma só chamada de `Maintain` → resumo criado e bruta apagada); `TestMaintainIdempotent` (chamar duas vezes não muda o resumo); resumo com 31 dias é apagado; apagar o servidor apaga todo o histórico; `History(id, "2d", now)` → `ErrBadRange`; amostra vazia ainda atualiza `LastSeen`.
- [ ] **Step 2:** `make test` → FAIL.
- [ ] **Step 3:** Implementar, com índices por `(server_id, ts)`. `make test` → PASS.
- [ ] **Step 4:** Commit `feat: histórico com resumo e limpeza`.

### Task 7: Senha do administrador e sessões

**Files:** Create: `internal/store/admin.go` e teste, `cmd/ncc-panel/{main,password}.go`, `cmd/ncc-panel/password_test.go`

**Interfaces — Produces:**

```go
var ErrWeakPassword error
func (s *Store) HasPassword() (bool, error)
func (s *Store) SetPassword(plain string) error // 8 a 72 bytes; encerra todas as sessões
func (s *Store) CheckPassword(plain string) (bool, error)
func (s *Store) CreateSession(now time.Time) (string, error) // vale 7 dias; guarda só o hash
func (s *Store) ValidSession(id string, now time.Time) (bool, error)
func (s *Store) DeleteSession(id string) error
```

Comando: `ncc-panel set-password [--data DIR]`, que pede a senha duas vezes sem eco (lê uma linha da entrada padrão se não for terminal). Se o usuário atual não for o dono de `DIR`, sai com erro mostrando `sudo -u ncc-panel ncc-panel set-password`. `Maintain` também apaga sessões vencidas.

- [ ] **Step 1:** Testes: senha certa e errada; 7 bytes e 73 bytes → `ErrWeakPassword`; sessão válida em 6 dias e inválida em 7 dias + 1 s; trocar a senha invalida sessões; `checkDataOwner(dir, uid)` com uid diferente do dono → erro contendo `sudo -u ncc-panel`.
- [ ] **Step 2:** `make test` → FAIL.
- [ ] **Step 3:** Implementar com bcrypt. `make test` → PASS.
- [ ] **Step 4:** Commit `feat: senha do administrador e sessões`.

### Task 8: HTTP: recebimento e login

**Files:** Create: `internal/web/{server,ingest,auth}.go` e testes

**Interfaces:**
- Consumes: `store`, `proto`.
- Produces: `web.New(st *store.Store, opts Options) http.Handler` com `Options{PublicURL string; Now func() time.Time}`; middleware `requireSession`.

| Rota | Resposta |
|---|---|
| `POST /api/v1/metrics` | 204; 401 código; 413 acima de `MaxBodyBytes`; 400 JSON ou `Validate` |
| `GET /api/auth/status` | `{"password_set":bool,"logged_in":bool}` |
| `POST /api/login` `{"password"}` | 204 + cookie; 401; 409 sem senha definida; 429 |
| `POST /api/logout` | 204 |

Regras: horário da amostra = `Now()`. Cookie `ncc_session`, `HttpOnly`, `SameSite=Strict`, `Path=/`, 7 dias. Após 5 falhas do mesmo IP em 5 minutos, 429 até a janela passar (IP de `RemoteAddr`). Rotas que alteram dados no painel exigem `Content-Type: application/json`. Todas as respostas levam `Content-Security-Policy: default-src 'self'; style-src 'self' 'unsafe-inline'` e `X-Content-Type-Options: nosniff`. Erros em JSON `{"error":"mensagem em português"}`.

- [ ] **Step 1:** Testes cobrindo cada linha da tabela, mais: o horário gravado é o de `Now`; a sexta tentativa dá 429 mesmo com a senha certa e volta a funcionar após 5 minutos.
- [ ] **Step 2:** `make test` → FAIL.
- [ ] **Step 3:** Implementar com `http.ServeMux`. `make test` → PASS.
- [ ] **Step 4:** Commit `feat: recebimento de métricas e login`.

### Task 9: HTTP: servidores, histórico e serviço do painel

**Files:** Create: `internal/web/{servers,command,status}.go` e testes. Modify: `internal/web/server.go`, `cmd/ncc-panel/main.go`

**Interfaces:**
- Consumes: Tasks 5, 6 e 8.
- Produces: `Status(lastSeen *time.Time, now time.Time) string` (`"waiting"`, `"online"`, `"offline"`); `BaseURL(publicURL, host string) (string, error)`; `InstallCommand(base, token string) string`, igual a `curl -fsSL <base>/install.sh | sudo sh -s -- --token <token>`.

Todas com sessão:

| Rota | Resposta |
|---|---|
| `GET /api/servers` | lista: `id, name, status, seconds_since, cpu, mem, disk, uptime_seconds` (nulos se não online) |
| `POST /api/servers` `{"name"}` | 201 `{id, token, command}`; 400; 409 |
| `GET /api/servers/{id}` | `id, name, status, seconds_since, latest` |
| `PATCH /api/servers/{id}` `{"name"}` | 204 |
| `DELETE /api/servers/{id}` | 204 |
| `POST /api/servers/{id}/token` | `{token, command}` |
| `GET /api/servers/{id}/history?range=` | `Series`; 400 período inválido |

Regras: ordem da lista: offline primeiro, depois os demais, cada grupo por nome sem diferenciar maiúsculas. `disk` = maior percentual entre as partições. `BaseURL` usa `PublicURL` se definida; senão `http://` + `Host`, aceito só se casar com `^([A-Za-z0-9.-]+|\[[0-9a-fA-F:]+\])(:[0-9]{1,5})?$`; senão, 400.

Comando: `ncc-panel serve [--listen :8080] [--data /var/lib/ncc-panel] [--public-url URL]` (também `NCC_PUBLIC_URL`); roda `Maintain` ao iniciar e a cada minuto; limites de tempo no `http.Server`; desligamento limpo.

- [ ] **Step 1:** Testes: `Status` em 29 s → `online`, 30 s → `offline`, `nil` → `waiting`; ordenação com `zeta` offline, `Beta` online, `alfa` aguardando → `zeta, alfa, Beta`; toda rota sem sessão → 401; `TestBaseURLRejectsInjection` com `a;rm -rf /`, `$(id)`, `a b` e vazio → erro, `192.168.0.10:8080` e `[fd00::1]:8080` → aceitos.
- [ ] **Step 2:** `make test` → FAIL.
- [ ] **Step 3:** Implementar. `make test` → PASS.
- [ ] **Step 4:** Commit `feat: api de servidores e serviço do painel`.

### Task 10: Instalador do agente

**Files:** Create: `internal/web/assets/install.sh`, `internal/web/assets/ncc-agent.service`, `internal/web/install.go` e teste

**Interfaces:**
- Consumes: `BaseURL`; binários em `internal/web/dist/` (`//go:embed all:dist`).
- Produces, sem sessão: `GET /install.sh` (script com o endereço do painel inserido, unidade systemd incluída) e `GET /download/ncc-agent-linux-{amd64|arm64}` (404 para outro nome ou binário ausente).

O script (`sh` POSIX, `set -eu`, corpo em `main` chamada na última linha, para um download cortado não executar pela metade):
- Exige root e systemd; aceita `--token CODIGO` (64 hexadecimais) e `--uninstall`; mensagens em português.
- `x86_64` → `amd64`; `aarch64`/`arm64` → `arm64`; outra arquitetura é erro.
- Baixa para arquivo temporário e só então move para `/usr/local/bin/ncc-agent`.
- Cria o usuário de sistema `ncc-agent` sem login; grava `/etc/ncc-agent/config` (`0640 root:ncc-agent`) sem o código aparecer em log; sem `--token`, mantém a configuração existente ou falha se não houver.
- `daemon-reload`, `enable`, `restart` e confirma com `systemctl is-active`.
- `--uninstall` remove serviço, binário, configuração e usuário, e pode ser repetido.

Unidade: `User=ncc-agent`, `EnvironmentFile=/etc/ncc-agent/config`, `Restart=always`, `RestartSec=5`, `StartLimitIntervalSec=0`, `After=network-online.target`, `Wants=network-online.target`, `NoNewPrivileges=true`, `ProtectSystem=strict`. Não usar `ProtectHome`, que falsearia o disco de `/home`.

- [ ] **Step 1:** Testes Go: o script servido contém o endereço do pedido; `Host` malicioso → 400; download de nome fora da lista e `../` → 404; `sh -n` no script renderizado passa.
- [ ] **Step 2:** `make test` → FAIL.
- [ ] **Step 3:** Implementar. `make test` → PASS. Rodar ShellCheck pela imagem `koalaman/shellcheck` → sem avisos.
- [ ] **Step 4:** Commit `feat: instalador do agente`.

### Task 11: Interface web

**Files:** Create: `internal/web/static/{index.html,style.css,app.js,api.js,list.js,detail.js,login.js,format.js}`, `internal/web/static/vendor/{uPlot.iife.min.js,uPlot.min.css,LICENSE}`, `internal/web/static.go` e teste

**Interfaces:** Consumes: rotas das Tasks 8 e 9. Rotas na página: `#/` e `#/servidor/{id}`.

Antes de desenhar, usar as skills `frontend-design:frontend-design` e `dataviz`.

Requisitos:
- Lista como no desenho: `NOME, STATUS, CPU, RAM, DISCO, NO AR HÁ`; status `aguardando`, `● online`, `○ offline` com "sem dados há …"; destaque com ⚠ a partir de 90% (nunca só por cor); estado vazio convidando a adicionar o primeiro.
- "Adicionar servidor": nome, depois o comando com botão copiar e o aviso de que o código não será mostrado de novo. `navigator.clipboard` não existe em HTTP: copiar selecionando o texto, com `document.execCommand("copy")`.
- Detalhe: sistema, carga e núcleos, serviços com falha, gráficos de CPU, RAM e swap, disco (uma linha por partição) e rede; seletor `1h 6h 24h 7d 30d`; renomear, gerar novo código e remover, os dois últimos com confirmação.
- Login; sem senha definida, mostra `sudo -u ncc-panel ncc-panel set-password`.
- Atualização a cada 10 s, sem sobrepor pedidos, pausada com a aba oculta; faixa "Sem contato com o painel" quando falhar; 401 volta ao login.
- Dados do servidor sempre via `textContent`. Tema claro e escuro por `prefers-color-scheme`. Utilizável a 375 px.

- [ ] **Step 1:** Baixar o uPlot 1.6.32 (registro npm) para `vendor/`, com a licença.
- [ ] **Step 2:** Testes Go: `/` e cada arquivo respondem 200 com o tipo correto; nenhum arquivo fora de `vendor/` contém `innerHTML`, `http://` externo ou `https://` externo. `make test` → FAIL.
- [ ] **Step 3:** Implementar. `make test` → PASS.
- [ ] **Step 4:** Verificar no navegador com o painel local e um agente real: login, adicionar, ficar online, gráficos, offline após parar o agente, renomear, novo código, remover; um nome `<img src=x onerror=alert(1)>` aparece como texto; temas claro e escuro; largura 375 px; console sem erros.
- [ ] **Step 5:** Commit `feat: interface web`.

### Task 12: Instalação do painel, testes de ponta a ponta e README

**Files:** Create: `deploy/install-panel.sh`, `test/e2e/e2e_test.go`, `test/systemd/{Dockerfile,run.sh}`, `README.md`. Modify: `Makefile`

`install-panel.sh` (com sudo, após `make build`): aceita `--port N` e `--uninstall` (preserva os dados); copia `bin/ncc-panel` para `/usr/local/bin`; cria o usuário `ncc-panel`; unidade com `StateDirectory=ncc-panel`, `Restart=always`, `NoNewPrivileges=true`, `ProtectSystem=strict`; habilita, inicia e mostra o endereço e o comando de senha.

- [ ] **Step 1:** `TestEndToEnd` (build tag `e2e`): sobe `bin/ncc-panel` em porta livre e diretório temporário, define a senha, entra, cria um servidor, roda o agente real; em até 40 s o status é `online` com CPU, RAM e disco; mata o agente; em até 45 s é `offline`. `make e2e` → PASS.
- [ ] **Step 2:** `make test-install`: contêiner Debian 13 com systemd (`--privileged`), roda os dois instaladores; verifica serviços ativos, agente rodando como `ncc-agent`, configuração `0640`, servidor online, serviço volta após reinício do contêiner, reexecução sem erro e `--uninstall` limpo. Saída final `OK`.
- [ ] **Step 3:** README em português: o que é, requisitos, instalar o painel, definir a senha, fixar o IP, adicionar e remover servidores, atualizar, backup de `/var/lib/ncc-panel` e a limitação do HTTP sem criptografia.
- [ ] **Step 4:** `make vet test build e2e test-install` → tudo PASS.
- [ ] **Step 5:** Commit `feat: instalação do painel, testes de ponta a ponta e documentação`.
