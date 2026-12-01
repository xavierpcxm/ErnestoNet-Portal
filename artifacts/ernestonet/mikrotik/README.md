# ErnestoNet — pacote RouterOS v7

Este pacote adapta as páginas HotSpot fornecidas para a ErnestoNet e inclui
scripts de configuração e consulta. Ele funciona sem Supabase, Firebase ou
outro backend, mas o modo exclusivamente RouterOS tem limites importantes.

## O que funciona neste pacote

- Página de login HotSpot com autenticação `http-chap`.
- Páginas de status, logout, erro e redirecionamento, usando variáveis nativas
  do MikroTik.
- Perfil HotSpot para permitir até **3 sessões simultâneas** por usuário.
- Criação, bloqueio e remoção manual de usuários pelo terminal do RouterOS.
- Consulta manual de sessões ativas, recursos do roteador e logs.

O limite de 3 é de sessões simultâneas. O HotSpot não mantém por si só uma lista
confiável de três dispositivos registrados que o assinante possa administrar.
O script de remoção desconecta uma sessão por MAC; não cria um cadastro
persistente de dispositivos.

## O que não fica automático sem um backend

As páginas HotSpot são arquivos estáticos. O RouterOS não executa este painel
React, não oferece um banco de dados transacional para clientes/pagamentos e
não fornece um endpoint seguro de autocadastro para o formulário. Portanto,
este modo não implementa:

- autocadastro e criação automática de conta pelo cliente;
- criação e confirmação automática de PIX ou ativação pós-pagamento;
- configuração efetiva do preço a partir de uma tela;
- vencimento por data de calendário, bloqueio e renovação automáticos;
- painel web conectado com dados reais de clientes, pagamentos, assinaturas,
  dispositivos, usuários online e histórico;
- gestão de dispositivos registrados pelo cliente.

O atributo `limit-uptime=30d` do RouterOS mede tempo total conectado, não 30
dias corridos desde o pagamento. Não o use como substituto de uma data de
vencimento se o plano comercial for de calendário. O pacote deixa a expiração
de calendário como operação manual e não afirma que ela está automatizada.

O preço exibido pelo portal é configurável em
`hotspot/assets/plan-config.js` (defina `priceBRL` como um número, por exemplo
`49.90`, antes de enviar os arquivos). Esse valor é apenas texto informativo e
não cria uma cobrança. Os campos de integração em `config/ernestonet.example.json`
são somente uma estrutura editável. Eles não conectam um gateway. Cada banco/gateway
tem endpoints, autenticação, formato de QR Code e regras de confirmação
próprios. Não coloque tokens em HTML, JavaScript, arquivos servidos pelo
HotSpot ou no painel do cliente. Para ativar PIX automático com segurança,
será necessário escolher o provedor e adicionar um serviço confiável que valide
pagamentos e converse com o MikroTik.

## Pré-requisitos e segurança

1. Faça backup da configuração atual no WinBox ou no terminal (`/system
   backup save name=antes-ernestonet` e `/export file=antes-ernestonet`).
2. Confirme o RouterOS v7, a interface LAN e o bridge existente:
   `/system resource print`, `/interface bridge print` e
   `/ip address print`.
3. Confirme que o modo do dispositivo permite HotSpot:
   `/system device-mode print`. Se estiver bloqueado, siga a confirmação física
   exigida pelo próprio MikroTik; não tente contornar o bloqueio.
4. Mantenha o gerenciamento do roteador restrito à rede de administração.
   Não exponha WebFig, REST API, WinBox ou SSH diretamente à internet.
5. O perfil usa `http-chap`, que requer o `md5.js` original do diretório HotSpot
   criado pelo roteador. A senha não é enviada em texto puro, mas isso não
   substitui HTTPS. Para usar autenticação HTTPS, configure primeiro um
   certificado válido para um nome DNS que os clientes possam acessar.
6. Os arquivos HTML são personalizados para o idioma português e preservam as
   variáveis `$(...)` do RouterOS. Edite-os como texto, sem ferramentas que
   removam ou reescrevam essas variáveis.

## Instalação

### 1. Prepare a rede HotSpot

Use o bridge/VLAN da rede de clientes — nunca a interface WAN. Confira a
topologia antes de alterar qualquer configuração. No terminal, execute o
assistente:

```routeros
/ip hotspot setup
```

Selecione a interface LAN correta e informe o endereço, pool DHCP e nome DNS
apropriados à sua rede. O assistente cria o servidor e um perfil; confira os
nomes com:

```routeros
/ip hotspot print
/ip hotspot profile print
```

Não copie um endereço de exemplo sem conferir a faixa da sua LAN: isso pode
derrubar o acesso ao roteador ou criar conflito de IP.

### 2. Envie os arquivos

No WinBox, abra **Files** e envie a pasta `hotspot` deste pacote como uma pasta
chamada `ernestonet` para o armazenamento do roteador. Copie também o arquivo
`md5.js` do diretório HotSpot padrão gerado no passo anterior para
`ernestonet/md5.js`. Não sobrescreva nem apague o diretório HotSpot padrão.

Em armazenamento externo, use o caminho real indicado pelo RouterOS (por
exemplo, `/flash/ernestonet`). A documentação do seu build do RouterOS é a
referência para o caminho de `html-directory`.

### 3. Ajuste o perfil e crie o limite de sessões

Abra `mikrotik/scripts/configure-profile.rsc`, troque `hsprof1` pelo nome do
perfil encontrado no passo 1 e confirme o caminho HTML. Envie esse arquivo
para a raiz de **Files** no MikroTik e importe:

```routeros
/import file-name=configure-profile.rsc
```

O script cria/atualiza o perfil de usuário `ErnestoNet-30d` com `shared-users=3`
e aponta o perfil HotSpot para as páginas locais. Ele não cria clientes, não
altera a firewall e não muda o bridge nem o DHCP.

Ele também define `login-by=http-chap` no perfil escolhido, substituindo os
métodos de login que já estivessem habilitados nesse perfil. Confira o impacto
antes de importar em uma rede HotSpot existente.

### 4. Crie um acesso de teste manualmente

Use o WinBox em **IP → Hotspot → Users → Add** ou, em uma sessão segura de
administração, execute:

```routeros
/ip hotspot user add name="LOGIN_DE_TESTE" password="SENHA_UNICA" profile="ErnestoNet-30d" comment="Criado manualmente"
```

Troque os dois valores antes de executar; nunca reutilize essa senha de
exemplo. Para um limite de 30 dias de **uso conectado acumulado**, consulte a
seção seguinte antes de definir `limit-uptime=30d`. Não use esse limite se sua
regra comercial for 30 dias corridos.

### 5. Teste a experiência

Conecte um dispositivo à rede HotSpot e abra uma página HTTP para iniciar o
portal cativo. Teste login, status e logout. Teste a terceira sessão com o
mesmo usuário. A quarta sessão deve ser recusada pelo limite
`shared-users=3`. Não teste com credenciais reais de clientes.

## Operações manuais no RouterOS

```routeros
# Ver os usuários cadastrados
/ip hotspot user print detail

# Ver as sessões atualmente conectadas
/ip hotspot active print detail

# Desconectar uma sessão específica (substitua usuário e MAC)
/ip hotspot active remove [find where user="LOGIN" and mac-address="AA:BB:CC:DD:EE:FF"]

# Bloquear um usuário e desconectar as sessões dele
/ip hotspot user disable [find where name="LOGIN"]
/ip hotspot active remove [find where user="LOGIN"]

# Remover definitivamente um usuário
/ip hotspot user remove [find where name="LOGIN"]

# Consultar recursos do roteador e eventos recentes
/system resource print
/log print
```

Use `scripts/remove-device.example.rsc` como modelo para desconectar um único
MAC. O usuário precisa estar autenticado e o administrador precisa executar a
operação no roteador. Isso não equivale a um painel de dispositivos do cliente.

## Estrutura de dados

`config/ernestonet.example.json` registra o plano e os campos de integração
esperados sem incluir segredo real. `config/data-model.example.json` documenta
os registros que uma implementação completa precisaria persistir: clientes,
assinaturas, pagamentos, dispositivos, usuários e eventos.

Esses arquivos são modelos de configuração/documentação, não um banco de dados.
No modo RouterOS-only, os usuários HotSpot são os únicos registros operacionais
mantidos pelo roteador; comentários não substituem histórico de cobrança.

## PIX: configuração futura

Antes de qualquer integração, escolha o banco/gateway e obtenha sua
documentação de API. A integração deve validar a confirmação no servidor
confiável, verificar valor/moeda e identificador único da transação, impedir
repetição de callbacks e só então habilitar o usuário HotSpot. Uma tela no
navegador não deve chamar a API privada do banco diretamente nem conter seu
token. Este pacote não gera QR Code PIX nem verifica pagamentos.

## Fontes MikroTik

- [HotSpot — captive portal](https://help.mikrotik.com/docs/spaces/ROS/pages/56459266/HotSpot+-+Captive+portal)
- [HotSpot customisation](https://help.mikrotik.com/docs/spaces/ROS/pages/87162881/Hotspot+customisation)
- [RouterOS REST API](https://help.mikrotik.com/docs/spaces/ROS/pages/47579162/REST+API)
- [RouterOS scripting](https://help.mikrotik.com/docs/spaces/ROS/pages/47579229/Scripting)
