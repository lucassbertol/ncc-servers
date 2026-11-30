# Mural para TV: desenho

Data: 2026-11-30. Status: aguardando aprovação.

Itens marcados com **(proposta)** foram definidos por mim. Revise-os.

## Intenção

O painel será visto principalmente em uma TV, ligada a um PC, de longe e sem ninguém clicando. A interface deve ficar mais moderna e maior.

## Objetivos

- Ver a situação de todos os servidores de uma vez, legível à distância.
- Manter o login ativo sem renovar a senha.

**Fora do escopo:** alertas sonoros ou notificações, rodízio de telas, novas métricas, mudanças no agente.

**Não pode acontecer:** um servidor offline passar despercebido; números antigos parecerem atuais; a interface depender de internet.

## Caminhos considerados

| Caminho | A favor | Contra |
|---|---|---|
| **A. Mural como página inicial** | Uma tela só para usar e manter | A tabela deixa de existir |
| B. Tela separada "Modo TV" | Mantém a tabela | Duas telas; a TV precisa abrir o endereço certo |

**Escolhido por você: A.**

## Mural

```
Monitor de servidores        2 online      14:32   [Tela cheia] [+] [Sair]
┌──────────────────────────────┐ ┌──────────────────────────────┐
│ FOG                 ● online │ │ Câmeras             ● online │
│   CPU       RAM      DISCO   │ │   CPU       RAM      DISCO   │
│    1%       34%       52%    │ │    0%       41%       77%    │
│ ▁▁▂▁▁▃▁▁▁▂▁  CPU, última hora│ │ ▁▁▁▁▂▁▁▁▁▁▁  CPU, última hora│
└──────────────────────────────┘ └──────────────────────────────┘
```

- Um cartão por servidor, com nome, status, CPU, RAM, disco (a partição mais cheia) e o gráfico de CPU da última hora. Clicar abre o detalhe.
- Os cartões se ajustam à quantidade: poucos servidores, cartões grandes. **(proposta)** Em uma tela 1920 × 1080, até 24 servidores cabem sem rolagem; acima disso, a página rola.
- **(proposta)** Em cartões pequenos, o minigráfico some antes de os números ficarem ilegíveis.
- Offline aparece primeiro, com o cartão inteiro destacado e há quanto tempo está sem dados, sem números antigos. "Aguardando" tem aparência discreta.
- CPU, RAM ou disco a partir de 90% ganham destaque com cor e símbolo.
- **(proposta)** O cartão avisa quando há serviços com falha, com a quantidade.
- O cabeçalho mostra o total por status e um relógio.
- **(proposta)** Botão "Tela cheia"; nesse modo, os botões e o ponteiro do mouse somem após alguns segundos parados e voltam ao mexer.
- **(proposta)** Sem contato com o painel, um aviso grande aparece e os cartões ficam esmaecidos.
- Atualização a cada 10 segundos, como hoje.
- No celular, os cartões ficam em uma coluna com rolagem.

## Demais telas

Detalhe, login e janelas recebem o mesmo visual, com textos, botões e gráficos maiores. As funções não mudam. **(proposta)** O tema claro ou escuro continua seguindo o sistema do PC.

## Login

- Não vence enquanto o navegador estiver aberto.
- Termina ao clicar em **Sair** ou ao reiniciar o PC. Fechar o navegador também encerra. Um navegador configurado para restaurar a sessão anterior pode manter o login.
- **(proposta)** No painel, uma sessão sem uso por 30 dias é descartada, para não acumular acessos abandonados.
- Reiniciar o painel não derruba o login. Trocar a senha encerra todas as sessões.
- Substitui a sessão de 7 dias do desenho anterior.
- **Consequência:** quem usar o PC da TV tem acesso completo ao painel, inclusive para remover servidores.

## Restrições

- Mantém as regras atuais: nada externo, textos em português, nomes inseridos como texto.
- O painel é HTTP; por isso o navegador não permite que a página impeça a tela de apagar. Desligue a suspensão nas configurações do PC.
- **(proposta)** Navegador atual (Chrome, Edge ou Firefox) no PC.

## A cargo de quem programa

Aparência, tamanhos, como o resumo do histórico chega ao mural e testes. A atualização do painel não pode exigir mudar os agentes nem apagar dados.
