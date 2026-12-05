# ErnestoNet - RouterOS v7 templates; execute only after reviewing values
# Replace placeholders in WinBox WebFig or with variables in your policy.
:local ernestonetIP "172.29.0.2"
:local containerVeth "ernestonet-veth"

/interface/veth/add name=$containerVeth address=172.29.0.2/24 gateway=172.29.0.1
/interface/bridge/add name=container-bridge
/interface/bridge/port/add bridge=container-bridge interface=$containerVeth
/ip/address/add address=172.29.0.1/24 interface=container-bridge

/container/config/set registry-url=https://registry-1.docker.io tmpdir=tmp
/container/add name=ernestonet interface=$containerVeth root-dir=nand/ernestonet/env
  mounts=[find name=database] start-on-boothack=false
