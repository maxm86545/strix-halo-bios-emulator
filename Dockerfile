FROM debian:trixie-slim AS qemu

RUN apt-get update \
    && apt-get install -y --no-install-recommends \
        build-essential \
        ca-certificates \
        curl \
        libfdt-dev \
        libglib2.0-dev \
        libpixman-1-dev \
        libpng-dev \
        ninja-build \
        patch \
        pkg-config \
        python3 \
        python3-venv \
        xz-utils

COPY qemu /src

RUN /src/build.sh \
    && strip /src/build/qemu-system-x86_64 \
    && mkdir /share /strix \
    && cp -RL /src/build/qemu-bundle/usr/local/share/qemu/keymaps /share \
    && cp -L /src/build/qemu-bundle/usr/local/share/qemu/kvmvapic.bin /share \
    && cp /src/qemu-*/pc-bios/edk2-x86_64-code.fd.bz2 /strix \
    && mv /src/build/qemu-system-x86_64 /usr/local/bin \
    && rm -rf /src

ADD --checksum=sha256:4922d9885ac92d8ab58e5da4eb8ad6cbfbe651ea9cdc03a1ba67355e5ede83b1 \
    https://github.com/pbatard/UEFI-Shell/releases/download/26H2/shellx64.efi \
    /strix/

ADD --checksum=sha256:b1003a11b6e6e8d8f7f5e5586daae7f8ca651d8aee0aa155ff9ac841c48f52c6 \
    https://github.com/novnc/noVNC/archive/refs/tags/v1.7.0.tar.gz \
    /tmp/novnc.tar.gz

RUN mkdir /strix/novnc \
    && tar xzf /tmp/novnc.tar.gz -C /strix/novnc --strip-components=1 \
    && chmod -R a+rX /strix


FROM golang:1.27-trixie AS app

WORKDIR /src

COPY go.mod go.sum ./
RUN go mod download

COPY . .
RUN CGO_ENABLED=0 go build -trimpath -ldflags=-s -o /strix-halo-bios-emulator .


FROM debian:trixie-slim

RUN apt-get update \
    && apt-get install -y --no-install-recommends \
        7zip \
        libfdt1 \
        libglib2.0-0t64 \
        libpixman-1-0 \
        libpng16-16t64 \
    && rm -rf /var/lib/apt/lists/* \
    && useradd --create-home bios \
    && install -d -o bios /data

COPY --from=qemu /usr/local/bin/qemu-system-x86_64 /usr/local/bin/
COPY --from=qemu /share /usr/local/share/qemu
COPY --from=qemu /strix /usr/local/share/strix
COPY --from=app /strix-halo-bios-emulator /usr/local/bin/

ENV STRIX_DATA=/data

USER bios
VOLUME /data
EXPOSE 6080

ENTRYPOINT ["strix-halo-bios-emulator"]
CMD ["help"]
