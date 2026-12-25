NEEDS=$(for NEED in python3:python3 sudo:sudo smartctl:smartmontools; do PATH="$PATH:/usr/sbin:/sbin" command -v "${NEED%:*}" >/dev/null || echo "${NEED#*:}"; done)
[ -z "$NEEDS" ] || { apt-get update </dev/null; echo "$NEEDS" | DEBIAN_FRONTEND=noninteractive xargs apt-get install -y --no-install-recommends; }
cat > /usr/local/sbin/{{PROGRAM}} <<'END'
{{SCRIPT}}
END
chmod 755 /usr/local/sbin/{{PROGRAM}}
id {{USER}} >/dev/null 2>&1 || useradd --system --home-dir /var/lib/{{PROGRAM}} --shell /bin/sh {{USER}}
usermod --password '*' --append --groups "$(getent group _ssh ssh | head -n 1 | cut -d: -f1)" {{USER}}
install -d -m 755 /var/lib/{{PROGRAM}} /var/lib/{{PROGRAM}}/.ssh
echo 'restrict,command="sudo -n /usr/local/sbin/{{PROGRAM}}" {{KEY}} MagiRack' > /var/lib/{{PROGRAM}}/.ssh/authorized_keys
chmod 644 /var/lib/{{PROGRAM}}/.ssh/authorized_keys
echo '{{USER}} ALL=(root) NOPASSWD: /usr/local/sbin/{{PROGRAM}} ""' > /etc/sudoers.d/{{USER}}
chmod 440 /etc/sudoers.d/{{USER}}
pkill -f '^/usr/bin/python3 -I /usr/local/sbin/{{PROGRAM}}'
