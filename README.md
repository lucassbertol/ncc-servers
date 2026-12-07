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

Abra `https://IP-DA-MAQUINA:8443` (use o IP, não `localhost`) e entre com a senha. **Na primeira vez, o navegador mostra um aviso de segurança**: clique em **Avançado** e depois em **Continuar**. Isso é esperado: o painel usa um certificado próprio.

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
