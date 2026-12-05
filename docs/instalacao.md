# Instalação no MikroTik hEX E50UG

Este procedimento é um modelo de configuração. Não execute no roteador sem revisar o endereço e o HotSpot existente.

1. Confirme RouterOS v7.20 ou compatível e arquitetura ARM64.
2. Confirme espaço livre em `/disk1/nand` antes de importar containers.
3. Importe uma imagem `linux/arm64` validada para o E50UG.
4. Crie uma veth e um bridge dedicado ao container.
5. Monte um volume persistente em `/var/lib/ernestonet`.
6. Configure a imagem para iniciar na porta `8080`.
7. Configure o HotSpot para redirecionar o cliente não autenticado ao IP do container.
8. Restrinja os endpoints administrativos à rede local.
9. Configure backup em um pendrive montado separadamente.

O arquivo `mikrotik/ernestonet.rsc` contém exemplos estruturais, não um script pronto para aplicar sem adaptação.

## Variáveis obrigatórias

- `MASTER_BOOTSTRAP_PASSWORD`: senha inicial do usuário MASTER. Use mais de 12 caracteres.
- `ERNESTONET_DB`: caminho persistente do SQLite.
- `COOKIE_SECURE=true`: use HTTPS ou uma interface segura no HotSpot.
- `INFINITEPAY_*`: somente após fornecer credenciais válidas.
