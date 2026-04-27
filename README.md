# docker-zfs-plugin
Docker volume plugin for creating persistent volumes as a dedicated zfs dataset.

# Installation

Download the latest binary from github releases and place in `/usr/local/bin/`.

If using a systemd based distribution, copy
[docker-zfs-plugin.service](docker-zfs-plugin.service) to `/etc/systemd/system`.
Then enable and start the service with `systemctl daemon-reload && systemctl
enable docker-zfs-plugin.service && systemctl start docker-zfs-plugin.service`.

## Alpine Linux (OpenRC)

Install ZFS userspace and the plugin binary, then drop in the OpenRC files:

```sh
apk add zfs zfs-openrc docker
install -m 0755 docker-zfs-plugin /usr/local/bin/
install -m 0755 docker-zfs-plugin.initd /etc/init.d/docker-zfs-plugin
install -m 0644 docker-zfs-plugin.confd /etc/conf.d/docker-zfs-plugin
```

Edit `/etc/conf.d/docker-zfs-plugin` to set `DATASET_NAME` to your fully-qualified
ZFS dataset (e.g. `tank/docker-volumes`), then enable and start it before docker:

```sh
rc-update add zfs-import boot
rc-update add zfs-mount boot
rc-update add docker-zfs-plugin default
rc-service docker-zfs-plugin start
```

The init script declares `need zfs-import zfs-mount` and `before docker`, so
boot ordering is handled automatically. Logs go to
`/var/log/docker-zfs-plugin.log`.

* Usage

After the plugin is running, you can interact with it through normal `docker volume` commands.

Recently, support was added for passing in ZFS attributes from the `docker volume create` command:

`docker volume create -d zfs -o compression=lz4 -o dedup=on --name=tank/docker-volumes/data`

* Legacy

The driver was refactored to allow multiple pools and fully qualified dataset names. The master branch has removed all legacy naming options and now fully qualified dataset names are required. If you still have not converted to fully qualified names, please use the latest release in the v0.4.x line until you can switch to non-legacy volume names.
