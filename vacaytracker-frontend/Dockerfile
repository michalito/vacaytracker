# Build stage (SvelteKit 3 requires Node 22.17+)
FROM node:24-alpine AS builder

WORKDIR /app

# Install dependencies first (better caching)
COPY package*.json ./
RUN npm ci

# Copy source and build
COPY . .
RUN npm run build

# Runtime stage: adapter-node output, started with `node build`
FROM node:24-alpine

WORKDIR /app

# Production dependencies only (adapter-node keeps `dependencies` external)
COPY package*.json ./
RUN npm ci --omit=dev && npm cache clean --force

COPY --from=builder /app/build ./build

USER node

EXPOSE 3000

ENV NODE_ENV=production PORT=3000

CMD ["node", "build"]
