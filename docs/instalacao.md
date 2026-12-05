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
- `PAYMENT_PROVIDER=mercadopago` e `MERCADOPAGO_ACCESS_TOKEN`: token privado do Mercado Pago; não o coloque no frontend.
- `ROUTEROS_URL`, `ROUTEROS_USERNAME`, `ROUTEROS_PASSWORD`: REST HTTPS do RouterOS, com usuário de privilégios mínimos.
- `ROUTEROS_CA_CERT`: caminho para a CA do certificado HTTPS do roteador, quando não for confiável pelo sistema.

Configure o preço do plano no painel administrativo antes de receber pagamentos. Sem RouterOS configurado, o cadastro não provisiona HotSpot e a ativação/bloqueio de acesso falha explicitamente; sem Mercado Pago configurado, não é possível criar cobranças. O status de prontidão do painel informa a configuração, mas não substitui transações de teste e validação no hardware. Este ambiente de desenvolvimento não acessa o roteador nem uma conta de pagamento real.

Consulte [provedores de pagamento](./infinitepay.md) para a situação de Mercado Pago/InfinitePay e o procedimento para adicionar outros adaptadores.
