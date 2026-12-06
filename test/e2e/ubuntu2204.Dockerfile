FROM ubuntu:22.04
ENV DEBIAN_FRONTEND=noninteractive container=docker
RUN apt-get update && apt-get install -y --no-install-recommends systemd systemd-sysv dbus ca-certificates curl \
	nginx php8.1-fpm redis-server cron openssh-server procps iproute2 \
	&& apt-get clean && rm -rf /var/lib/apt/lists/* \
	&& systemctl enable nginx php8.1-fpm redis-server cron ssh \
	&& systemctl mask systemd-logind getty.target console-getty.service
STOPSIGNAL SIGRTMIN+3
CMD ["/lib/systemd/systemd"]
