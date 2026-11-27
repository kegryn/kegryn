# Build RTPengine from a pinned upstream commit.
ARG DEBIAN_VERSION=trixie
ARG RTPENGINE_VERSION=mr26.0.1.29
ARG RTPENGINE_COMMIT=2725b6276e3df9801a6c0e8a7acba6dc2420f833

FROM debian:${DEBIAN_VERSION}-slim AS build

ARG RTPENGINE_VERSION
ARG RTPENGINE_COMMIT
ENV DEBIAN_FRONTEND=noninteractive

RUN apt-get update \
    && apt-get install -y --no-install-recommends \
        build-essential \
        ca-certificates \
        curl \
        default-libmysqlclient-dev \
        git \
        gperf \
        iproute2 \
        iptables \
        libavcodec-extra \
        libavfilter-dev \
        libbcg729-dev \
        libcurl4-openssl-dev \
        libevent-dev \
        libhiredis-dev \
        libiptc-dev \
        libjson-glib-dev \
        libjwt-dev \
        libmnl-dev \
        libncursesw5-dev \
        libnftnl-dev \
        libopus-dev \
        libpcap-dev \
        libpcre2-dev \
        libspandsp-dev \
        libssl-dev \
        libwebsockets-dev \
        make \
        markdown \
        patch \
    && rm -rf /var/lib/apt/lists/*

WORKDIR /usr/src/rtpengine

RUN git init \
    && git remote add origin https://github.com/sipwise/rtpengine.git \
    && git fetch --depth=1 origin "refs/tags/${RTPENGINE_VERSION}" \
    && git checkout --detach FETCH_HEAD \
    && test "$(git rev-parse HEAD)" = "${RTPENGINE_COMMIT}"

WORKDIR /usr/src/rtpengine/daemon

RUN make -j"$(nproc)" rtpengine \
    && strip -o /usr/local/bin/rtpengine rtpengine

FROM debian:${DEBIAN_VERSION}-slim AS runtime

ENV DEBIAN_FRONTEND=noninteractive

RUN apt-get update \
    && apt-get install -y --no-install-recommends \
        iproute2 \
        iptables \
        libglib2.0-0 \
        libavcodec-extra \
        libavfilter10 \
        libbcg729-0 \
        libcurl4 \
        libevent-2.1-7 \
        libhiredis1.1.0 \
        libip6tc2 \
        libjson-glib-1.0-0 \
        libjwt2 \
        libmariadb3 \
        libmnl0 \
        libncursesw6 \
        libnftnl11 \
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
