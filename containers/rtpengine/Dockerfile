# Build RTPengine from a pinned upstream release.
ARG DEBIAN_VERSION=trixie
ARG RTPENGINE_VERSION=mr26.0.1.29

FROM debian:${DEBIAN_VERSION}-slim AS build

ARG RTPENGINE_VERSION

ENV DEBIAN_FRONTEND=noninteractive

RUN apt-get update \
    && apt-get install -y --no-install-recommends \
        build-essential \
        ca-certificates \
        git \
        gperf \
        libavcodec-extra \
        libavfilter-dev \
        libbcg729-dev \
        libcodec2-dev \
        libcurl4-openssl-dev \
        libevent-dev \
        libglib2.0-dev \
        libhiredis-dev \
        libiptc-dev \
        libjson-glib-dev \
        libjwt-dev \
        libncursesw5-dev \
        libopus-dev \
        libpcap-dev \
        libpcre2-dev \
        libspandsp-dev \
        libssl-dev \
        libwebsockets-dev \
        make \
        patch \
    && rm -rf /var/lib/apt/lists/*

WORKDIR /usr/src/rtpengine

RUN git clone --depth 1 --branch "${RTPENGINE_VERSION}" \
        https://github.com/sipwise/rtpengine.git .

WORKDIR /usr/src/rtpengine/daemon

RUN make -j"$(nproc)" rtpengine \
    && strip -o /usr/local/bin/rtpengine rtpengine

FROM debian:${DEBIAN_VERSION}-slim AS runtime

ENV DEBIAN_FRONTEND=noninteractive

RUN apt-get update \
    && apt-get install -y --no-install-recommends \
        libavcodec-extra \
        libavfilter10 \
        libbcg729-0 \
        libcurl4 \
        libevent-2.1-7 \
        libevent-pthreads-2.1-7 \
        libglib2.0-0 \
        libhiredis1.1.0 \
        libip4tc2 \
        libip6tc2 \
        libjson-glib-1.0-0 \
        libjwt2 \
        libmariadb3 \
        libncursesw6 \
        libopus0 \
        libpcap0.8 \
        libpcre2-8-0 \
        libspandsp2 \
        libssl3 \
        libwebsockets19 \
    && rm -rf /var/lib/apt/lists/*

RUN groupadd --system --gid 10001 rtpengine \
    && useradd --system --uid 10001 --gid rtpengine \
        --home-dir /var/lib/rtpengine --create-home \
        --shell /usr/sbin/nologin rtpengine \
    && install -d -o rtpengine -g rtpengine -m 0750 /run/rtpengine

COPY --from=build /usr/local/bin/rtpengine /usr/local/bin/rtpengine
COPY --chmod=0755 entrypoint.sh /usr/local/bin/kegryn-rtpengine-entrypoint
COPY rtpengine.conf /etc/rtpengine/rtpengine.conf

EXPOSE 2223/udp 30000-39999/udp

USER rtpengine
ENTRYPOINT ["/usr/local/bin/kegryn-rtpengine-entrypoint"]
