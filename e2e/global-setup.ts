import { chromium, FullConfig } from "@playwright/test";
import * as crypto from "crypto";
import * as fs from "fs";
import * as path from "path";

const AUTH_FILE = path.join(__dirname, ".auth/state.json");

function generateTOTP(base32Secret: string): string {
  const alphabet = "ABCDEFGHIJKLMNOPQRSTUVWXYZ234567";
  const normalized = base32Secret.toUpperCase().replace(/=+$/, "");
  const bytes: number[] = [];
  let bits = 0;
  let val = 0;
  for (const ch of normalized) {
    const idx = alphabet.indexOf(ch);
    if (idx < 0) continue;
    val = (val << 5) | idx;
    bits += 5;
    if (bits >= 8) {
      bytes.push((val >>> (bits - 8)) & 0xff);
      bits -= 8;
    }
  }
  const key = Buffer.from(bytes);
  const counter = Math.floor(Date.now() / 1000 / 30);
  const msg = Buffer.alloc(8);
  msg.writeBigInt64BE(BigInt(counter));
  const hmac = crypto.createHmac("sha1", key).update(msg).digest();
  const offset = hmac[hmac.length - 1] & 0x0f;
  const code = ((hmac.readUInt32BE(offset) & 0x7fffffff) % 1_000_000)
    .toString()
    .padStart(6, "0");
  return code;
}

async function waitForURL(url: string, timeoutMs = 30_000): Promise<void> {
  const deadline = Date.now() + timeoutMs;
  while (Date.now() < deadline) {
    try {
      const res = await fetch(url);
      if (res.ok || res.status < 500) return;
    } catch {
      // not ready yet
    }
    await new Promise(r => setTimeout(r, 1000));
  }
  throw new Error(`Timed out waiting for ${url}`);
}

export default async function globalSetup(_config: FullConfig) {
  const totpSecret = process.env.TEST_TOTP_SECRET;
  if (!totpSecret) {
    console.log("[global-setup] TEST_TOTP_SECRET not set — skipping auth setup");
    return;
  }

  const smBase = process.env.BASE_URL ?? "http://localhost:8099";
  const amBase = process.env.TEST_ACCOUNT_MANAGER_URL ?? "http://localhost:3099";
  const username = process.env.TEST_ADMIN_USERNAME ?? "alice";
  const password = process.env.TEST_ADMIN_PASSWORD ?? "password1234";

  console.log("[global-setup] Waiting for services...");
  await Promise.all([
    waitForURL(`${smBase}/health`),
    waitForURL(`${amBase}/api/setup/status`),
  ]);

  fs.mkdirSync(path.dirname(AUTH_FILE), { recursive: true });

  const browser = await chromium.launch();
  const context = await browser.newContext({ ignoreHTTPSErrors: true });
  const page = await context.newPage();

  try {
    await page.goto(`${smBase}/oauth/start`);

    // Wait for account-manager's authorize form.
    await page.waitForSelector('input[name="username"]', { timeout: 15_000 });

    await page.fill('input[name="username"]', username);
    await page.fill('input[name="password"]', password);
    await page.fill('input[name="totp"]', generateTOTP(totpSecret));
    await page.click('button[name="decision"][value="allow"]');

    // Wait until the browser returns to service-manager (cookie is set).
    await page.waitForURL(url => url.href.startsWith(smBase), { timeout: 15_000 });

    await context.storageState({ path: AUTH_FILE });
    console.log(`[global-setup] Auth state saved to ${AUTH_FILE}`);
  } finally {
    await browser.close();
  }
}
