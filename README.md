# Monitor de servidores

Painel web para a rede local que mostra se os seus servidores Linux estão no ar e o uso de CPU, RAM, swap, disco e rede, com histórico de 30 dias e os serviços do systemd em falha. É um painel de consulta: não envia alertas nem executa comandos.

```
[servidor: ncc-agent] --a cada 10 s--> [ncc-panel + SQLite] <-- navegador
```

O painel não guarda senha nem chave de nenhum servidor. O agente roda sem privilégios e não abre portas.

## Telas

Os servidores das imagens são fictícios.

### Modo desktop

![Tabela com seis servidores: um offline, um com disco em 93% e um com serviço em falha](imagens/modo-desktop.png)

### Modo TV

![Mural com um cartão por servidor, números grandes e gráfico de CPU da última hora](imagens/modo-tv.png)

### Detalhe de um servidor

![Uso atual, informações do sistema e gráficos de histórico de um servidor](imagens/detalhe.png)

## Requisitos

- Painel e servidores na mesma rede local, **que você considere confiável** (veja [Segurança](#segurança)).
- Linux com systemd, em `amd64` ou `arm64`.
- Nos servidores: `curl`, e o pacote `dbus` para a lista de serviços com falha.
- Para compilar: `make` e Go 1.27, ou Docker (o `Makefile` usa a imagem `golang:1.27` quando não há Go).

## Instalar o painel

Na máquina que vai hospedá-lo, dentro deste repositório:

```bash
make build
```

```bash
sudo ./deploy/install-panel.sh
```

```bash
sudo -u ncc-panel /usr/local/bin/ncc-panel set-password
```

Abra `http://IP-DA-MAQUINA:8080`. Para usar outra porta (de 1024 a 65535), instale com `--port 9090`. Se houver firewall, libere a porta para a rede local. Para compilar em uma máquina e instalar em outra, copie as pastas `bin` e `deploy`; as duas precisam ter a mesma arquitetura.

### Endereço fixo

Os agentes enviam dados para um endereço fixo. Dê à máquina do painel um IP fixo (ou uma reserva no roteador) ou um nome que não mude.

O comando de instalação usa o endereço que está no seu navegador. **Acesse o painel pelo IP da rede, não por `localhost`**, ou fixe o endereço em `/etc/ncc-panel/env`:

```
NCC_PUBLIC_URL=http://192.168.0.10:8080
```

Depois reinicie com `sudo systemctl restart ncc-panel`.

## Login

O acesso vale enquanto o navegador estiver aberto: termina ao clicar em **Sair**, ao fechar o navegador ou ao reiniciar o computador. Um navegador configurado para restaurar a sessão anterior pode mantê-lo. No painel, um acesso sem uso por 30 dias é descartado, e trocar a senha encerra todos.

Quem usar um computador com o painel aberto tem acesso completo, inclusive para remover servidores.

## Adicionar um servidor

1. No painel, clique em **Adicionar servidor** e informe um nome.
2. Cole no servidor o comando mostrado. Ele pede sudo, instala o agente e o inicia.

O código aparece uma única vez. Se perder, abra o servidor e use **Gerar novo código**. Cada máquina precisa do próprio código.

Para monitorar a máquina do painel, adicione-a como qualquer outro servidor.

## Modo desktop e modo TV

O painel abre no **modo desktop**: uma tabela compacta, com um bloco por servidor acima dela. O botão **Modo TV** muda para o mural e entra em tela cheia; **Modo desktop** volta. Cada navegador lembra o modo escolhido. Esc sai da tela cheia sem sair do modo TV.

No modo TV há um cartão por servidor, com CPU, RAM, o disco mais cheio, o gráfico de CPU da última hora e o aviso de serviços com falha. Os cartões diminuem conforme entram servidores; em Full HD, até 24 cabem sem rolagem. Servidores offline aparecem primeiro, em vermelho.

- Use Chrome, Edge ou Firefox atualizados no computador ligado à TV.
- Depois de recarregar a página, clique em **Tela cheia**; os botões e o ponteiro somem quando o mouse fica parado.
- Desligue a suspensão e o apagamento de tela nas configurações do computador: a página não consegue impedir isso.
- Se as bordas forem cortadas, ajuste o tamanho da imagem na TV (modo "PC" ou "ajustar à tela").

## Remover um servidor

Use **Remover** no painel (apaga o histórico). No servidor, desinstale o agente:

```bash
curl -fsSL http://IP-DO-PAINEL:8080/install.sh | sudo sh -s -- --uninstall
```

## Atualizar

No painel, atualize o código e rode de novo `make build` e `sudo ./deploy/install-panel.sh` (copiando antes `bin` e `deploy`, se compilar em outra máquina). Os dados são mantidos. Depois, recarregue a página no navegador. Os agentes só precisam ser atualizados quando mudarem. Em cada servidor, o agente é atualizado com:

```bash
curl -fsSL http://IP-DO-PAINEL:8080/install.sh | sudo sh
```

Se o endereço do painel mudar, rode esse mesmo comando com o endereço novo em cada servidor: o código é mantido. Use o IP da rede, não `localhost`.

## Backup

Tudo fica em `/var/lib/ncc-panel`. Pare o serviço antes de copiar:

```bash
sudo systemctl stop ncc-panel
```

```bash
sudo cp -a /var/lib/ncc-panel ~/ncc-panel-backup
```

```bash
sudo systemctl start ncc-panel
```

## Segurança

A comunicação é **HTTP, sem criptografia**. Quem conseguir capturar ou alterar o tráfego da rede local pode ler a senha do painel e os códigos dos agentes, e pode trocar o instalador ou o agente baixado, que são executados no servidor. Não exponha o painel à internet.

## Se algo não funcionar

| Sintoma | Onde olhar |
|---|---|
| Servidor fica "aguardando" | `journalctl -u ncc-agent` no servidor: endereço do painel e firewall |
| "código recusado pelo painel" | O código foi trocado ou o servidor removido; gere um novo |
| Sem lista de serviços | Instale o pacote `dbus` no servidor |
| Painel não abre | `journalctl -u ncc-panel` na máquina do painel |

## Desenvolvimento

| Comando | O que faz |
|---|---|
| `make test` | Testes |
| `make test-js` | Testes da interface (precisa de Node 22) |
| `make vet` | Análise estática |
| `make build` | Compila o agente (duas arquiteturas) e o painel |
| `make e2e` | Painel e agente reais, do envio até o "offline" |
| `make test-install` | Instaladores num contêiner Debian **privilegiado** com systemd |
