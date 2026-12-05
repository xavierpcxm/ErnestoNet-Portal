# InfinitePay

InfinitePay é a única integração externa permitida.

Não coloque token, segredo ou chave privada no frontend, nos arquivos HTML/JS ou no arquivo `.env` copiado para o pendrive.

Configure no container:

- `INFINITEPAY_CREATE_URL`
- `INFINITEPAY_CHECK_URL`
- `INFINITEPAY_TOKEN`
- `INFINITEPAY_WEBHOOK_SECRET`

Os endpoints de criação e consulta devem ser fornecidos pelo contrato da conta InfinitePay. A implementação não inventa URLs ou credenciais.

Estado atual:

- Cobrança local: implementada.
- Proteção contra confirmação duplicada: implementada no banco.
- Ativação de assinatura após confirmação: implementada.
- Consulta automática à API InfinitePay: exige credenciais e endpoints reais.
- Confirmação recebida: exige `Authorization: Bearer <INFINITEPAY_WEBHOOK_SECRET>`.
- Alteração no MikroTik após confirmação: preparada como integração separada e não executada.
