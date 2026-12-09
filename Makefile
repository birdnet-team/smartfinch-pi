IMAGE?=smartfinch-pi-build
CONTAINER_NAME?=smartfinch-pi-gorun
OUT_ARMV7=app-armv7
OUT_ARM64=app-arm64
PI_USER?=admin
PI_HOST?=raspberrypi.local
PI_TARGET=$(PI_USER)@$(PI_HOST)
PI_UPLOAD_PATH?=/tmp/smartfinch.new
PI_UNIT_UPLOAD_PATH?=/tmp/smartfinch.service.new
PI_INSTALL_PATH?=/opt/smartfinch/smartfinch
PI_SERVICE?=smartfinch.service
# Build version shown in the app (settings -> system status).
VERSION?=$(shell git describe --always --dirty 2>/dev/null || echo dev)

.PHONY: build-armv7 build-arm64 copy-pi install-pi verify-pi deploy-pi clean

build-armv7:
	-docker rm $(CONTAINER_NAME)
	docker build --build-arg VERSION=$(VERSION) --build-arg TARGETOS=linux --build-arg TARGETARCH=arm --build-arg TARGETVARIANT=v7 -t $(IMAGE) .
	docker create --name $(CONTAINER_NAME) $(IMAGE)
	docker cp $(CONTAINER_NAME):/out/app ./$(OUT_ARMV7)
	docker rm $(CONTAINER_NAME)

build-arm64:
	-docker rm $(CONTAINER_NAME)
	docker build --build-arg VERSION=$(VERSION) --build-arg TARGETOS=linux --build-arg TARGETARCH=arm64 -t $(IMAGE) .
	docker create --name $(CONTAINER_NAME) $(IMAGE)
	docker cp $(CONTAINER_NAME):/out/app ./$(OUT_ARM64)
	docker rm $(CONTAINER_NAME)

copy-pi: build-arm64
	scp ./$(OUT_ARM64) $(PI_TARGET):$(PI_UPLOAD_PATH)
	scp deploy/systemd/smartfinch.service $(PI_TARGET):$(PI_UNIT_UPLOAD_PATH)
	scp deploy/systemd/smartfinch-update.service $(PI_TARGET):/tmp/smartfinch-update.service.new
	scp deploy/systemd/smartfinch-reset.service $(PI_TARGET):/tmp/smartfinch-reset.service.new
	scp deploy/tune-host.sh $(PI_TARGET):/tmp/smartfinch-tune-host.sh.new
	scp deploy/avahi/smartfinch-http.service $(PI_TARGET):/tmp/smartfinch-http.service.new
	scp deploy/networkmanager/smartfinch-captive.conf $(PI_TARGET):/tmp/smartfinch-captive.conf.new
	scp deploy/birdnet/birdnet_server.py $(PI_TARGET):/tmp/birdnet_server.py.new

# Installs the unit files (app, update unit F-39, reset unit F-72) on every
# deploy so a fresh Pi works on the first run. The reset unit is enabled: it
# is the way back after a forgotten settings password and does nothing
# without the reset file.
# Host tuning (swap on low memory, WLAN power saving off, WLAN watchdog) runs
# on every deploy as in deploy-pi.ps1; best effort, a tuning problem must not
# block the deploy.
# The DNS-SD record (F-55) and the hotspot's captive portal DNS (F-02) as in
# install-smartfinch.sh; the latter applies the next time the hotspot starts.
# The BirdNET sidecar script is updated when the sidecar is installed (venv,
# model and unit stay a one-time install) and restarted only when it changed;
# before the app, which drops spectrograms of an older rendering style when
# it starts, so they are rendered again by the new sidecar.
install-pi: copy-pi
	ssh -t $(PI_TARGET) 'set -eu; \
		sudo install -d -o root -g root -m 0755 /opt/smartfinch; \
		sudo install -d -o root -g root -m 0750 /var/lib/smartfinch; \
		sudo install -o root -g root -m 0755 "$(PI_UPLOAD_PATH)" "$(PI_INSTALL_PATH)"; \
		sudo rm -f "$(PI_UPLOAD_PATH)"; \
		sudo install -o root -g root -m 0644 "$(PI_UNIT_UPLOAD_PATH)" "/etc/systemd/system/$(PI_SERVICE)"; \
		sudo rm -f "$(PI_UNIT_UPLOAD_PATH)"; \
		sudo install -o root -g root -m 0644 /tmp/smartfinch-update.service.new /etc/systemd/system/smartfinch-update.service; \
		sudo rm -f /tmp/smartfinch-update.service.new; \
		sudo install -o root -g root -m 0644 /tmp/smartfinch-reset.service.new /etc/systemd/system/smartfinch-reset.service; \
		sudo rm -f /tmp/smartfinch-reset.service.new; \
		sudo sh /tmp/smartfinch-tune-host.sh.new || echo "WARN: host tuning failed - see messages above" >&2; \
		sudo rm -f /tmp/smartfinch-tune-host.sh.new; \
		sudo install -d -o root -g root -m 0755 /etc/avahi/services /etc/NetworkManager/dnsmasq-shared.d; \
		sudo install -o root -g root -m 0644 /tmp/smartfinch-http.service.new /etc/avahi/services/smartfinch-http.service; \
		sudo install -o root -g root -m 0644 /tmp/smartfinch-captive.conf.new /etc/NetworkManager/dnsmasq-shared.d/smartfinch-captive.conf; \
		sudo rm -f /tmp/smartfinch-http.service.new /tmp/smartfinch-captive.conf.new; \
		if [ -d /opt/smartfinch/birdnet/venv ]; then \
			if cmp -s /tmp/birdnet_server.py.new /opt/smartfinch/birdnet/birdnet_server.py; then \
				echo "BirdNET sidecar unchanged"; \
			else \
				sudo install -o root -g root -m 0755 /tmp/birdnet_server.py.new /opt/smartfinch/birdnet/birdnet_server.py; \
				sudo systemctl restart birdnet-server.service; \
				echo "BirdNET sidecar updated and restarted"; \
			fi; \
		else \
			echo "NOTE: BirdNET sidecar not installed - one-time install, see documentation/deployment.md" >&2; \
		fi; \
		rm -f /tmp/birdnet_server.py.new; \
		sudo systemctl daemon-reload; \
		sudo systemctl enable "$(PI_SERVICE)" smartfinch-reset.service; \
		sudo systemctl restart "$(PI_SERVICE)"'

verify-pi:
	ssh -t $(PI_TARGET) 'set -eu; \
		sudo systemctl --no-pager --full status "$(PI_SERVICE)"; \
		pid=$$(pgrep -xo smartfinch || true); \
		if [ -z "$$pid" ]; then \
			echo "ERROR: smartfinch process not running"; \
			exit 1; \
		fi; \
		exe=$$(sudo readlink -f /proc/$$pid/exe); \
		echo "running binary: $$exe"; \
		if [ "$$exe" != "$(PI_INSTALL_PATH)" ]; then \
			echo "ERROR: unexpected binary path (wanted $(PI_INSTALL_PATH))"; \
			exit 1; \
		fi'

deploy-pi: install-pi verify-pi

clean:
	rm -f ./$(OUT_ARMV7) ./$(OUT_ARM64)
	-docker rm $(CONTAINER_NAME)
