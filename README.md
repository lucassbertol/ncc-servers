# Monitor de servidores

Painel web para a rede local que mostra se os seus servidores Linux estão no ar e o uso de CPU, RAM, swap, disco e rede, com histórico de 30 dias e os serviços do systemd em falha. Também envia avisos pelo Telegram. Não executa comandos nos servidores.

```
[servidor: ncc-agent] --HTTPS, a cada 10 s--> [ncc-panel + SQLite] <--HTTPS-- navegador
```

O painel não guarda senha nem chave de nenhum servidor. O agente roda sem privilégios e não abre portas.

## Começo rápido

### 1. Instalar o painel

Numa máquina Linux que fique sempre ligada, com `git`, `make` e Docker (ou Go 1.27):

```bash
git clone https://github.com/lucassbertol/ncc-servers.git
```

```bash
cd ncc-servers && make build
```

```bash
sudo ./deploy/install-panel.sh
```

```bash
sudo -u ncc-panel /usr/local/bin/ncc-panel set-password
```

O painel passa a rodar sozinho, inclusive depois de reiniciar a máquina. Se houver firewall, libere a porta **8443**.

Abra `https://IP-DA-MAQUINA:8443` (use o IP, não `localhost`) e entre com a senha. **Na primeira vez, o navegador mostra um aviso de segurança**: clique em **Avançado** e depois em **Continuar**. Isso é esperado (veja [Certificado](#certificado) para que ele não apareça mais).

Se a porta 8080 já for usada por outro programa, instale com `sudo ./deploy/install-panel.sh --redirect-port off`.

### 2. Adicionar um servidor

1. No painel, clique em **Adicionar servidor** e dê um nome.
2. Copie o comando que aparece.
3. Cole no terminal do servidor a ser monitorado (ele pede o sudo).

Em alguns segundos o servidor aparece **online**.

### 3. Receber avisos no Telegram

1. No Telegram, converse com **@BotFather**, envie `/newbot` e copie o token.
2. Mande uma mensagem ao seu bot, ou adicione-o ao grupo que vai receber os avisos.
3. No painel, clique em **Configurações**, cole o token, clique em **Detectar chat**, escolha o chat e **Salvar**.
4. Clique em **Enviar mensagem de teste** para conferir.
5. Abra cada servidor e, na seção **Avisos**, marque o que quer acompanhar, ajuste os limites e clique em **Salvar avisos**.

A máquina do painel precisa de acesso à internet para falar com o Telegram.

## Telas

Os servidores, endereços e o chat do Telegram das imagens são fictícios.

### Modo desktop

![Tabela com seis servidores, com IP e tempo desde a última atualização: um offline, um com disco em 93% e um com serviço em falha](imagens/modo-desktop.png)

### Modo TV

![Mural com um cartão por servidor, números grandes, IP, tempo de atualização e gráfico de CPU da última hora](imagens/modo-tv.png)

### Detalhe de um servidor, com os avisos

![Uso atual, sistema, a seção de avisos com um disco em alerta e a verificação diária, e os gráficos de histórico](imagens/detalhe-avisos.png)

### Configuração do Telegram

![Tela de configuração do bot do Telegram, com o token oculto e o chat escolhido](imagens/configuracoes.png)

## Requisitos

- Painel e servidores na mesma rede local (veja [Segurança](#segurança)).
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

Abra `https://IP-DA-MAQUINA:8443`. A porta 8080 só redireciona o navegador para o endereço novo. Para mudar as portas, instale com `--port 9443` e `--redirect-port 9080` (ou `--redirect-port off`), entre 1024 e 65535. Se houver firewall, libere a porta do HTTPS para a rede local. Para compilar em uma máquina e instalar em outra, copie as pastas `bin` e `deploy`; as duas precisam ter a mesma arquitetura.

### Certificado

O painel cria o próprio certificado na primeira inicialização. Como nenhuma autoridade pública o assina, o navegador avisa no primeiro acesso.

**Antes de digitar a senha**, confira a impressão digital. Na máquina do painel:

```bash
sudo -u ncc-panel /usr/local/bin/ncc-panel certificate
```

Ela precisa ser igual à que o navegador mostra no certificado da autoridade ("Monitor de servidores").

Para o aviso sumir, importe a autoridade uma vez em cada computador. Baixe o arquivo em `https://IP-DA-MAQUINA:8443/ca.crt`, confira a impressão digital e importe:

- **Chrome e Edge no Windows:** abra o arquivo, **Instalar certificado**, "Máquina local", **Colocar todos os certificados no repositório**, **Autoridades de Certificação Raiz Confiáveis**.
- **Firefox:** Configurações, Privacidade e Segurança, **Ver certificados**, Autoridades, **Importar**, e marque a confiança para sites.
- **Chrome no Linux:** `chrome://certificate-manager`, importar como autoridade confiável.

Sem importar, o tráfego também é criptografado, mas o navegador não consegue confirmar que é o seu painel; um aviso que reapareça sem motivo merece desconfiança.

A autoridade só pode assinar endereços de rede local e os nomes do painel. O certificado é reemitido sozinho quando o IP muda ou antes de vencer, sem nova importação.

### Endereço fixo

Os agentes enviam dados para um endereço fixo. Dê à máquina do painel um IP fixo (ou uma reserva no roteador) ou um nome que não mude.

Os comandos usam o endereço que está no seu navegador. **Acesse o painel pelo IP da rede, não por `localhost`**, ou fixe o endereço em `/etc/ncc-panel/env`:

```
NCC_PUBLIC_URL=https://192.168.0.10:8443
```

Depois reinicie com `sudo systemctl restart ncc-panel`. Se o IP mudar, use **Atualizar agente** no painel (já no endereço novo) e rode o comando em cada servidor.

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

## Avisos pelo Telegram

1. No Telegram, converse com **@BotFather**, envie `/newbot` e copie o token.
2. Mande uma mensagem ao seu bot, ou adicione-o ao grupo que vai receber os avisos.
3. No painel, clique em **Configurações**, cole o token, use **Detectar chat**, escolha o chat e **Salvar**.
4. Use **Enviar mensagem de teste** para conferir.

A máquina do painel precisa acessar `api.telegram.org` na porta 443.

O token e o chat ficam só na máquina do painel, gravados no banco **criptografados** com uma chave em `/etc/ncc-panel/secret.key`, criada pelo instalador. O token nunca volta para o navegador. Uma cópia do banco sozinha não revela o token; **guarde o backup da chave separado do backup do banco**. Quem tem root na máquina do painel ligada consegue ler o token.

### Avisos de cada servidor

Na página de cada servidor, a seção **Avisos** tem uma linha por item: fora do ar, CPU, RAM, swap, cada disco e serviços com falha. Em cada uma:

- **Ligado:** se o item gera aviso.
- **Limite:** a porcentagem que dispara o aviso.
- **Avisar após:** por quanto tempo seguido o item precisa ficar acima do limite.
- **Lembrar a cada:** de quanto em quanto tempo o aviso se repete enquanto continuar acima, ou nunca.
- **Testar:** manda agora o valor atual do item.

Exemplo: CPU com limite 90%, avisar após 5 min e lembrar a cada 10 min. Se a CPU ficar em 90% ou mais por 5 minutos, chega um aviso; se continuar, outro a cada 10 minutos; depois de 1 minuto abaixo do limite, chega "voltou ao normal". Uma leitura abaixo antes dos 5 minutos zera a contagem.

Padrões: fora do ar após 1 min sem dados; CPU e RAM em 90% por 5 min; discos em 85% na hora; serviços com falha na hora; lembrete a cada 10 min. Swap começa desligado. Enquanto um servidor está fora do ar, os outros avisos dele ficam suspensos.

**Verificação diária** (desligada por padrão): todo dia, no horário escolhido, envia se o servidor está online, fora do ar desde quando, ou se nunca enviou dados. Se o painel estava parado no horário, envia quando voltar, no mesmo dia; nunca duas vezes no mesmo dia.

Os avisos saem um de cada vez, com 3 segundos entre eles, para o Telegram não recusar mensagens. Depois de reiniciar, o painel não repete avisos já enviados e espera 2 minutos antes de avisar "fora do ar".

## Remover um servidor

Use **Remover** no painel (apaga o histórico). A mesma janela mostra o comando que desinstala o agente do servidor.

## Atualizar

No painel, atualize o código e rode de novo `make build` e `sudo ./deploy/install-panel.sh` (copiando antes `bin` e `deploy`, se compilar em outra máquina). Os dados e o certificado são mantidos. Depois, recarregue a página no navegador.

Os agentes só precisam ser atualizados quando mudarem: em cada servidor, rode o comando de **Atualizar agente**. O código é mantido.

### Vindo de uma versão em HTTP

1. Instale a versão nova do painel; ele passa para a porta 8443 e a antiga fica redirecionando.
2. Libere a 8443 no firewall, se houver.
3. Acesse `https://IP:8443`, confira o certificado e entre.
4. **Troque a senha** (`set-password`): a antiga trafegou sem criptografia.
5. Em cada servidor, use **Gerar novo código** e rode o comando. Até lá ele aparece offline.

## Backup

Tudo fica em `/var/lib/ncc-panel`, inclusive as chaves do certificado: guarde a cópia com cuidado. A chave da configuração do Telegram fica à parte, em `/etc/ncc-panel/secret.key`; sem ela, o Telegram precisa ser configurado de novo. Se essa pasta for perdida, será preciso importar um certificado novo nos navegadores e reinstalar os agentes. Pare o serviço antes de copiar:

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

Todo o tráfego usa HTTPS. Os agentes e o instalador só aceitam o painel que tem a chave instalada, mesmo que outro se apresente no mesmo endereço.

O HTTPS não protege contra quem usa um computador com o painel aberto, contra a invasão da máquina do painel, nem contra prosseguir em um aviso de certificado sem conferir. Não exponha o painel à internet.

## Se algo não funcionar

| Sintoma | Onde olhar |
|---|---|
| Servidor fica "aguardando" | `journalctl -u ncc-agent` no servidor: endereço do painel e firewall (porta 8443) |
| "certificado do painel não confere" | O painel ganhou outra chave ou o endereço é de outra máquina; rode o comando de **Atualizar agente** |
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
