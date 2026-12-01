# Modelo opcional para uso somente pelo administrador do RouterOS.
# Troque os dois campos abaixo, execute uma vez e apague o arquivo depois.
# O arquivo editado contem a senha do assinante em texto legivel.
:local customerLogin "TROQUE_POR_LOGIN"
:local customerPassword "TROQUE_POR_SENHA_UNICA"
:local customerComment "ERNESTONET | PAGAMENTO_CONFIRMADO_MANUALMENTE | VENCIMENTO_MANUAL"

:if ($customerLogin = "TROQUE_POR_LOGIN") do={ :error "Edite customerLogin antes de executar." }
:if ($customerPassword = "TROQUE_POR_SENHA_UNICA") do={ :error "Edite customerPassword antes de executar." }
:if ([:len [/ip hotspot user profile find where name="ErnestoNet-30d"]] = 0) do={
    :error "Perfil ErnestoNet-30d nao existe. Importe configure-profile.rsc primeiro."
}
:if ([:len [/ip hotspot user find where name=$customerLogin]] > 0) do={
    :error "Esse login ja existe. Nao sobrescreva um assinante existente."
}

/ip hotspot user add name=$customerLogin password=$customerPassword profile="ErnestoNet-30d" comment=$customerComment
:put ("Usuario " . $customerLogin . " criado sem limite automatico por data.")
