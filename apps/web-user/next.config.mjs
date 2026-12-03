/** @type {import('next').NextConfig} */
// Fixed project-local output only; production never honors the test fixture gate.
const careHttpTest = process.env.CARE_BROWSER_FIXTURE === "true" && process.env.NODE_ENV !== "production";
const nextConfig = {
  ...(careHttpTest ? { distDir: ".next/care-intake-http-test", typescript: { tsconfigPath: ".next/care-intake-http-tsconfig.json" } } : {}),
  reactStrictMode: true,
  poweredByHeader: false,
  output: "standalone",
  // The disposable Identity BFF fixture shares cookies on numeric loopback.
  allowedDevOrigins: ["127.0.0.1"],
  experimental: {
    cpus: 1
  },
  images: {
    remotePatterns: [
      { protocol: "https", hostname: "lh3.googleusercontent.com" },
      { protocol: "https", hostname: "cdn.omama.vn" },
      { protocol: "https", hostname: "res.cloudinary.com" },
      { protocol: "https", hostname: "img.vietqr.io" },
      { protocol: "https", hostname: "vietqr.app" }
    ]
  }
};

export default nextConfig;
