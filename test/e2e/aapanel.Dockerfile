# A plain container laid out like an aaPanel server (no systemd): nginx under
# /www/server/nginx, controlled by /etc/init.d/nginx. Run it with --init so
# stopped processes are reaped.
FROM ubuntu:22.04
ENV DEBIAN_FRONTEND=noninteractive
RUN apt-get update && apt-get install -y --no-install-recommends nginx-core procps curl ca-certificates \
	&& apt-get clean && rm -rf /var/lib/apt/lists/* \
	&& mkdir -p /www/server/panel /www/server/nginx/sbin /www/server/nginx/conf /www/server/nginx/logs \
	&& ln -s /usr/sbin/nginx /www/server/nginx/sbin/nginx \
	&& echo "1.24.0" > /www/server/nginx/version.pl
COPY aapanel/nginx.conf /www/server/nginx/conf/nginx.conf
COPY aapanel/nginx.init /etc/init.d/nginx
RUN chmod 0755 /etc/init.d/nginx
CMD ["sh", "-c", "/etc/init.d/nginx start && exec sleep infinity"]
