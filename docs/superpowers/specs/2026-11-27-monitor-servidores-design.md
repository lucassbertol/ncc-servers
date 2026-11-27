# Monitor de servidores Linux: desenho

Data: 2026-11-27. Status: aguardando aprovação.

Itens marcados com **(proposta)** foram definidos por mim, não pedidos por você. Revise-os.

## Intenção

Uma aplicação web leve, rodando 24/7, para olhar a situação de servidores Linux em um só lugar: se estão ativos, uso de CPU, de RAM e outros indicadores básicos. É um painel de consulta.

## Objetivos

- Ver numa única tela quais servidores estão ativos e como está o consumo de cada um.
- Consultar o histórico recente de um servidor.
- Adicionar um servidor colando um comando nele.
- Consumir poucos recursos, no painel e nos agentes.
- Funcionar sem intervenção, inclusive após reinicializações.

**(proposta)** Sinal de sucesso: um servidor novo aparece no painel em menos de um minuto após o comando, e um servidor desligado aparece como offline em até 40 segundos.

## Fora do escopo

- Alertas (e-mail, chat ou outros).
- Execução de comandos nos servidores.
- Vários usuários ou permissões.
- Acesso pela internet e HTTPS.
- Windows, métricas por contêiner e distribuições sem systemd.

## O que não pode acontecer

- A aplicação guardar senha ou chave de acesso de qualquer servidor.
- O agente aceitar conexões ou comandos.
- O agente rodar como root.
- O banco crescer sem limite.

## Restrições

- Painel e servidores estão na mesma rede local.
- Instalar programas nos servidores é permitido.
- **(proposta)** Nada depende de internet em execução: telas, scripts e agente são servidos pelo próprio painel.
- **(proposta)** Dimensionado para até 100 servidores.
- **(proposta)** Servidores Linux com systemd, em `amd64` ou `arm64`.

## Caminhos considerados

| Caminho | A favor | Contra |
|---|---|---|
| **A. Agente próprio que envia os dados** | Sem credenciais, sem portas abertas nos servidores, painel sob medida | O agente precisa ser mantido |
| B. `node_exporter` com painel próprio | Coletor maduro e completo | O painel precisa alcançar cada servidor; porta a proteger |
| C. Ferramenta pronta (ex.: Beszel) | Funciona quase sem programar | Visual e funções são os dela |

**Escolhido por você: A.** O acesso por SSH com usuário e senha, a ideia inicial, foi descartado: como é possível instalar um agente, não há motivo para a aplicação guardar acesso aos servidores.

## Arquitetura

```
[servidor: ncc-agent] --POST a cada 10 s--> [ncc-panel + SQLite] <-- navegador
```

**(proposta)** Dois programas em Go, no mesmo repositório, cada um um único binário:

- **ncc-agent:** coleta as métricas e as envia ao painel.
- **ncc-panel:** recebe e guarda as métricas, serve a interface web, o script de instalação e os binários do agente.

O banco é SQLite. A interface vai embutida no binário do painel.

## Agente

Coleta e envia a cada 10 segundos **(proposta)**:

| Dado | Detalhe |
|---|---|
| CPU | Percentual total de uso |
| Carga | Médias de 1, 5 e 15 minutos, e número de núcleos |
| RAM e swap | Usado e total; RAM usada = total menos disponível |
| Disco | Usado e total por ponto de montagem de disco real (ignora `tmpfs`, `squashfs`, `overlay` e similares) |
| Rede | Bytes por segundo recebidos e enviados, somando as interfaces físicas ou principais (ignora `lo` e interfaces de contêiner) |
| Sistema | Nome da máquina, IP, distribuição, kernel, tempo no ar |
| Serviços | Nomes dos serviços do systemd em estado de falha |

- Roda como serviço do systemd, com usuário sem privilégios, reiniciando sozinho em caso de erro.
- Só faz conexões de saída.
- **(proposta)** Se o painel estiver inacessível, descarta a amostra e tenta de novo no ciclo seguinte. O gráfico fica com um buraco nesse período.
- O horário de cada amostra é o do painel no recebimento, para não depender do relógio dos servidores.
- Se uma coleta específica falhar, envia as demais.

## Cadastro de um servidor

1. No painel, clicar em "Adicionar servidor" e informar um nome.
2. O painel mostra o comando, com um código exclusivo daquele servidor:

   ```bash
   curl -fsSL http://IP-DO-PAINEL:8080/install.sh | sudo sh -s -- --token CODIGO
   ```

3. Você cola o comando no servidor. O script baixa o agente do painel, cria o usuário, grava a configuração (legível só pelo agente e pelo root) e inicia o serviço.
4. O servidor passa de "aguardando" para "online".

- **(proposta)** O código aparece uma única vez; o painel guarda só o hash. Se for perdido, gera-se um novo, que invalida o anterior.
- Rodar o script de novo atualiza ou reconfigura o agente.
- O script tem uma opção para desinstalar.
- Remover um servidor no painel pede confirmação, revoga o código e apaga o histórico.
- É possível renomear um servidor.
- **(proposta)** Os nomes são únicos. Cada máquina precisa do próprio código: se duas usarem o mesmo, os dados se misturam.
- **(proposta)** O endereço no comando é o que você usou no navegador. Há uma configuração para fixá-lo. O painel deve ter IP fixo ou nome estável na rede.

## Telas

Em português, atualizando sozinhas a cada 10 segundos, com tema claro ou escuro conforme o sistema **(proposta)**.

**Lista de servidores** (página inicial):

```
Servidores                               [+ Adicionar servidor]

NOME      STATUS         CPU    RAM    DISCO    NO AR HÁ
web-01    ● online       12%    48%    61%      34 dias
db-01     ● online       71%    83%    90% ⚠    12 dias
backup    ○ offline      sem dados há 5 min
```

- Status: **aguardando** (nunca enviou), **online** ou **offline** (30 segundos sem dados).
- A coluna DISCO mostra a partição mais cheia.
- **(proposta)** CPU, RAM ou disco a partir de 90% ganham destaque visual.
- **(proposta)** Servidores offline aparecem no topo; os demais, em ordem alfabética.

**Detalhe do servidor:**

- Dados do sistema, carga e serviços com falha (situação atual).
- Gráficos de CPU, RAM e swap, disco e rede.
- Períodos: 1 h, 6 h, 24 h, 7 dias e 30 dias.
- Renomear, gerar novo código e remover.

**Entrada:** tela de login com a senha do administrador.

## Histórico

**(proposta)**

- Amostras de 10 segundos guardadas por 24 horas.
- Resumos de 5 minutos (média e máximo) guardados por 30 dias.
- Limpeza automática dos dados vencidos.

## Segurança

- Um único administrador. **(proposta)** A senha é definida por um comando na máquina do painel, também usado para trocá-la; assim, ninguém na rede a define antes de você.
- Senha guardada com hash próprio para senhas; sessão por cookie válida por 7 dias **(proposta)**; limite de tentativas de login.
- Enquanto não houver senha, a tela de login mostra o comando para defini-la e não libera acesso.
- Cada agente só consegue enviar dados do próprio servidor.
- O painel valida o conteúdo e o tamanho do que recebe.
- **Limitação aceita (proposta):** a comunicação é HTTP, sem criptografia. Quem conseguir capturar o tráfego da rede local pode ler a senha do painel e os códigos dos agentes, e pode alterar o instalador, que roda com sudo. Isso supõe uma rede confiável. Se não for o seu caso, o HTTPS entra no escopo.

## Instalação do painel

**(proposta)** Roda como serviço do systemd em uma máquina Linux da rede, na porta 8080 (configurável), com os dados em `/var/lib/ncc-panel`. Instalado por um script no repositório. Para monitorar a própria máquina do painel, instala-se o agente nela.

## Testes

- Leitura das métricas, a partir de arquivos de exemplo do `/proc`.
- Recebimento, autenticação, cálculo de status, resumo e limpeza do histórico.
- Teste de ponta a ponta: um agente real enviando a um painel real, e o servidor passando a offline quando o agente para.
- Instalação e desinstalação em uma distribuição com systemd.

## A cargo de quem programa

Bibliotecas, organização do código, esquema do banco, formato das mensagens, biblioteca de gráficos (embutida) e acabamento visual.
