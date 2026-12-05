# Instalação no MikroTik hEX E50UG

Este procedimento é um modelo de configuração. Não execute no roteador sem revisar o endereço e o HotSpot existente.

1. Confirme RouterOS v7.20 ou compatível e arquitetura ARM64.
2. Confirme espaço livre em `/disk1/nand` antes de importar containers.
3. Importe uma imagem `linux/arm64` validada para o E50UG.
4. Crie uma veth e um bridge dedicado ao container.
5. Monte um volume persistente em `/var/lib/ernestonet`.
6. Configure a imagem para iniciar na porta `8080`.
7. Configure o HotSpot para redirecionar o cliente não autenticado ao IP do container e confirme o fluxo de autenticação no RouterOS.
8. Restrinja os endpoints administrativos à rede local.
9. Configure backup em um pendrive montado separadamente.

O arquivo `mikrotik/ernestonet.rsc` contém exemplos estruturais, não um script pronto para aplicar sem adaptação. Com REST HTTPS configurada, o backend cria um usuário HotSpot desabilitado durante o cadastro, libera após conferir o pagamento no provedor, e bloqueia/desconecta ao bloquear ou expirar a assinatura. A expiração é verificada a cada minuto. O RouterOS e o fluxo de redirecionamento precisam ser testados no equipamento real antes de uso.

## Variáveis obrigatórias

- `MASTER_USERNAME` e `MASTER_BOOTSTRAP_PASSWORD`: usuário e senha inicial do administrador. Use uma senha forte; não publique `.env`.
- `ERNESTONET_DB`: caminho persistente do SQLite.
- `COOKIE_SECURE=true`: use HTTPS para o portal.
- `PAYMENT_CONFIG_ENCRYPTION_KEY`: chave Base64 de 32 bytes para criptografar segredos configurados no painel. Gere com `openssl rand -base64 32`, mantenha o mesmo valor após reinicializações e guarde-o junto ao plano de recuperação; não o coloque no frontend.
- `ROUTEROS_URL`, `ROUTEROS_USERNAME`, `ROUTEROS_PASSWORD`: REST HTTPS do RouterOS, com usuário de privilégios mínimos.
- `ROUTEROS_CA_CERT`: caminho para a CA do certificado HTTPS do roteador, quando não for confiável pelo sistema.

Configure o preço do plano e o provedor na aba **Meios de pagamento** do painel antes de receber pagamentos. Atualmente, Mercado Pago PIX e InfinitePay checkout hospedado possuem adaptadores. Configure os campos apresentados, salve, teste quando o provedor oferecer verificação segura e ative o provedor principal para novas cobranças. A troca não altera cobranças pendentes. Efí Bank, PagBank e Asaas aparecem apenas como integrações futuras e não podem receber cobranças ainda. Sem RouterOS configurado, a ativação/bloqueio de acesso falha explicitamente; sem provedor ativo e método habilitado, não é possível criar cobranças.

Consulte [provedores de pagamento](./infinitepay.md) para a situação de Mercado Pago/InfinitePay e o procedimento para adicionar outros adaptadores.
