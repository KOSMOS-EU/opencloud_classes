# Build stage
FROM docker.io/node:20-alpine AS builder

WORKDIR /app
COPY package*.json ./
RUN npm install

COPY . .
RUN npm run build

# Final stage - minimal image with just the built files
FROM docker.io/alpine:3.20

WORKDIR /usr/share/nginx/html/classes
COPY --from=builder /app/dist/ ./

# The entrypoint copies the extension to the shared volume
ENTRYPOINT ["/bin/sh"]
CMD ["-c", "rm -rf /apps/classes && cp -R /usr/share/nginx/html/classes/ /apps/"]
