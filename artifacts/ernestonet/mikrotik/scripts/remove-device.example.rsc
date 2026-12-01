# Desconecta uma sessao HotSpot pelo usuario e MAC.
# Isso nao remove um dispositivo de uma lista persistente: o RouterOS
# registra somente a sessao ativa neste momento.
:local customerLogin "TROQUE_POR_LOGIN"
:local deviceMac "AA:BB:CC:DD:EE:FF"

:if ($customerLogin = "TROQUE_POR_LOGIN") do={ :error "Edite customerLogin antes de executar." }
:local activeSession [/ip hotspot active find where user=$customerLogin and mac-address=$deviceMac]
:if ([:len $activeSession] = 0) do={
    :put "Nenhuma sessao ativa encontrada para esse usuario e MAC."
} else={
    /ip hotspot active remove $activeSession
    :put "Sessao desconectada. O usuario podera autenticar novamente."
}
