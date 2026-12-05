# syntax=docker/dockerfile:1

# ==============================================================================
# Stage 1: go-builder - Install Go toolchain and CLI utilities
# ==============================================================================
FROM quay.io/fedora/fedora:latest AS go-builder

RUN dnf install -y --setopt=install_weak_deps=False \
        git unzip curl gcc \
    && dnf clean all

ENV GOENV_ROOT="/opt/goenv"
ENV GOPATH="/opt/go"
ENV PATH="$GOPATH/bin:$GOENV_ROOT/shims:$GOENV_ROOT/bin:$PATH"

RUN mkdir -p /opt/go && \
    git clone --depth=1 https://github.com/go-nv/goenv.git /opt/goenv && \
    eval "$(goenv init -)" && \
    GO_VER="$(goenv install --list | tr -d ' ' | grep -E '^1\.[0-9]+\.[0-9]+$' | tail -n1)" && \
    test -n "${GO_VER}" && \
    goenv install "${GO_VER}" && \
    goenv global "${GO_VER}" && \
    go install github.com/go-task/task/v3/cmd/task@latest && \
    go install github.com/golang-migrate/migrate/v4/cmd/migrate@latest && \
    go install golang.org/x/tools/gopls@latest && \
    go install github.com/go-delve/delve/cmd/dlv@latest && \
    goenv rehash

# ==============================================================================
# Stage 2: python-builder - Build Python 3.12 /opt/venv with uv
# ==============================================================================
FROM quay.io/fedora/fedora:latest AS python-builder

RUN dnf install -y --setopt=install_weak_deps=False \
        curl \
        ca-certificates \
        gcc \
        g++ \
        python3-pip \
    && dnf clean all

RUN curl -LsSf https://astral.sh/uv/install.sh | sh
ENV PATH="/root/.local/bin:$PATH"

RUN UV_LINK_MODE=copy uv venv --python 3.12 /opt/venv && \
    UV_CONCURRENT_REQUESTS=1 uv pip install --python /opt/venv/bin/python \
        --index-url https://pypi.flatt.tech/simple/ \
        --upgrade pip setuptools wheel && \
    UV_CONCURRENT_REQUESTS=1 uv pip install --python /opt/venv/bin/python \
        --index-url https://pypi.flatt.tech/simple/ \
        aider-chat google-cloud-aiplatform

# ==============================================================================
# Stage 3: Final - Fedora runtime environment
# ==============================================================================
FROM quay.io/fedora/fedora:latest AS runtime

ARG dir="."

RUN dnf update -y && \
    dnf install -y --setopt=install_weak_deps=False \
        mysql postgresql awscli libxcrypt-compat curl \
    && dnf clean all

RUN curl -sL https://taskfile.dev/install.sh | sh -s -- -b /usr/local/bin

COPY ${dir}/entrypoint.sh /opt/entrypoint.sh
COPY ${dir}/google-cloud-sdk.repo /etc/yum.repos.d/google-cloud-sdk.repo
RUN chmod +x /opt/entrypoint.sh && \
    bash -x /opt/entrypoint.sh install_package_groups && \
    bash -x /opt/entrypoint.sh install_packages && \
    bash -x /opt/entrypoint.sh install_google_cloud_sdk

# Copy /opt/venv and uv Python runtime data from python-builder
COPY --from=python-builder /opt/venv /opt/venv
COPY --from=python-builder /root/.local/share/uv /root/.local/share/uv

# Copy goenv and Go binaries from go-builder
COPY --from=go-builder /opt/goenv /opt/goenv
COPY --from=go-builder /opt/go /opt/go

ENV LANG=ja_JP.UTF-8 \
    PYENV_ROOT="" \
    GOENV_ROOT="/opt/goenv" \
    GOPATH="/opt/go"
ENV PATH="/opt/venv/bin:$GOPATH/bin:$GOENV_ROOT/shims:$GOENV_ROOT/bin:$PATH"

RUN printf 'eval "$(goenv init -)"\n' > /etc/profile.d/goenv.sh && \
    /opt/venv/bin/pip config --site set global.index-url https://pypi.flatt.tech/simple/

WORKDIR /opt/go_project

CMD ["bash"]
