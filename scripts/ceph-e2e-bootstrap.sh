#!/usr/bin/env bash
# Starts a one-node Ceph test cluster in the container of
# scripts/ceph-e2e-cluster.sh: one mon, one mgr, one OSD with a memory store,
# and the pool "rbd". It writes ceph.conf and the keyring of the user
# client.ronin to /etc/ceph (a bind mount). Then it waits. Test use only: the
# cluster keeps its data in memory and has one copy of each object.
set -euo pipefail
fsid=$(uuidgen)
cat > /etc/ceph/ceph.conf <<CONF
[global]
fsid = $fsid
mon_initial_members = mon0
mon_host = [v2:127.0.0.1:3300,v1:127.0.0.1:6789]
public_network = 127.0.0.0/8
auth_cluster_required = cephx
auth_service_required = cephx
auth_client_required = cephx
osd_pool_default_size = 1
osd_pool_default_min_size = 1
mon_allow_pool_size_one = true
mon_warn_on_pool_no_redundancy = false
osd_crush_chooseleaf_type = 0
osd_objectstore = memstore
memstore_device_bytes = 2147483648
osd_memory_target = 1073741824
log_to_stderr = false
log_file = /var/log/ceph/\$cluster-\$name.log
CONF
ceph-authtool --create-keyring /tmp/mon.keyring --gen-key -n mon. --cap mon 'allow *' >/dev/null
ceph-authtool --create-keyring /etc/ceph/ceph.client.admin.keyring --gen-key -n client.admin \
  --cap mon 'allow *' --cap osd 'allow *' --cap mgr 'allow *' --cap mds 'allow *' >/dev/null
chmod 600 /etc/ceph/ceph.client.admin.keyring
ceph-authtool /tmp/mon.keyring --import-keyring /etc/ceph/ceph.client.admin.keyring >/dev/null
monmaptool --create --addv mon0 '[v2:127.0.0.1:3300,v1:127.0.0.1:6789]' --fsid "$fsid" /tmp/monmap >/dev/null
mkdir -p /var/lib/ceph/mon/ceph-mon0 /var/log/ceph
ceph-mon --mkfs -i mon0 --monmap /tmp/monmap --keyring /tmp/mon.keyring
ceph-mon -i mon0 --setuser root --setgroup root
mkdir -p /var/lib/ceph/mgr/ceph-x
ceph auth get-or-create mgr.x mon 'allow profile mgr' osd 'allow *' mds 'allow *' > /var/lib/ceph/mgr/ceph-x/keyring
ceph-mgr -i x --setuser root --setgroup root
uuid=$(uuidgen)
id=$(ceph osd new "$uuid")
mkdir -p "/var/lib/ceph/osd/ceph-$id"
ceph auth get-or-create "osd.$id" mon 'allow profile osd' mgr 'allow profile osd' osd 'allow *' > "/var/lib/ceph/osd/ceph-$id/keyring"
ceph-osd -i "$id" --mkfs --osd-uuid "$uuid" --setuser root --setgroup root
ceph-osd -i "$id" --setuser root --setgroup root
ceph osd crush add-bucket node0 host >/dev/null
ceph osd crush move node0 root=default >/dev/null
ceph osd crush add "osd.$id" 1.0 host=node0 >/dev/null
for _ in $(seq 60); do ceph osd stat | grep -q '1 up' && break; sleep 1; done
ceph osd pool create rbd 8 >/dev/null
rbd pool init rbd
# The kernel client of Linux 6.17 can use only keys of the type "aes". Ceph
# 19.2.7 makes "aes256k" keys by default (ADR-0023, step 7).
ceph mon set auth_allowed_ciphers aes,aes256k
ceph mon set auth_preferred_cipher aes
ceph mon set auth_service_cipher aes
for _ in $(seq 30); do
  ceph mon dump 2>/dev/null | grep -q '^auth_preferred_cipher aes$' && break
  sleep 1
done
ceph mon dump 2>/dev/null | grep cipher
# The mon can refuse an "aes" key for some seconds after it shows the settings.
for _ in $(seq 30); do
  ceph auth get-or-create client.ronin mon 'profile rbd' osd 'profile rbd pool=rbd' > /etc/ceph/ceph.client.ronin.keyring && break
  sleep 1
done
test -s /etc/ceph/ceph.client.ronin.keyring
chmod 600 /etc/ceph/ceph.client.ronin.keyring
echo CEPH-READY
ceph -s
exec sleep infinity
