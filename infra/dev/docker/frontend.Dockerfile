FROM node:22.14.0-alpine
WORKDIR /workspace
COPY package.json package-lock.json ./
COPY apps/web/package.json apps/web/package.json
COPY packages/ui/package.json packages/ui/package.json
COPY packages/api-client/package.json packages/api-client/package.json
RUN npm ci
COPY apps/ apps/
COPY packages/ packages/
EXPOSE 5173
CMD ["sh", "-c", "npm ci && exec npm run dev"]
