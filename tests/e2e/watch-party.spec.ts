import {
  test,
  expect,
  type Browser,
  type BrowserContext,
  type Page,
} from "@playwright/test";
const base = process.env.PLAYWRIGHT_BASE_URL || "http://localhost:8080";
const key = process.env.OPERATOR_KEY;
async function operator(context: BrowserContext, path: string, body: unknown) {
  const r = await context.request.post(base + "/api/v1/demo/operator" + path, {
    headers: { "X-Demo-Operator-Key": key!, Origin: new URL(base).origin },
    data: body,
  });
  expect(r.ok(), `Operator ${path}: ${r.status()}`).toBeTruthy();
  return r;
}
async function loginShortcut(context: BrowserContext, accountAlias: string) {
  await operator(context, "/sessions/new", {
    accountAlias,
    role: accountAlias.startsWith("host") ? "HOST" : "GUEST",
  });
}
async function emailSignIn(page: Page, email: string) {
  const inbox=await page.request.get((process.env.MAILPIT_URL || "http://127.0.0.1:8025")+"/api/v1/messages");
  const previous=new Set<string>(((await inbox.json()).messages||[]).map((m:{ID:string})=>m.ID));
  await page.goto("/signin");
  await page.getByLabel("Email address").fill(email);
  await page.getByRole("button", { name: "Send verification code" }).click();
  await expect(page.getByLabel("Verification code")).toBeVisible();
  let code = "";
  await expect
    .poll(
      async () => {
        const response = await page.request.get(
          (process.env.MAILPIT_URL || "http://127.0.0.1:8025") +
            "/api/v1/messages",
        );
        if (!response.ok()) return "";
        const list = await response.json();
        for (const message of list.messages || []) {
          if(previous.has(message.ID))continue;
          if (
            !(message.To || []).some(
              (to: { Address: string }) => to.Address === email,
            )
          )
            continue;
          const full = await page.request.get(
            (process.env.MAILPIT_URL || "http://127.0.0.1:8025") +
              "/api/v1/message/" +
              message.ID,
          );
          const body = await full.json();
          code = (body.Text || "").match(/\b\d{6}\b/)?.[0] || "";
          if (code) return code;
        }
        return "";
      },
      { timeout: 20000, message: "Mailpit receives a verification code" },
    )
    .toMatch(/^\d{6}$/);
  await page.getByLabel("Verification code").fill(code);
  await page.getByRole("button", { name: "Verify & continue" }).click();
  await expect(
    page.getByRole("button", { name: "Create a watch party" }),
  ).toBeVisible();
}
async function createRoom(
  page: Page,
  emails = "guest.a@example.test",
  contentId = "sample-vod-1",
) {
  const home = await page.goto("/");
  expect(home?.status(), "Gateway serves the built frontend").toBe(200);
  await page.getByRole("button", { name: "Create a watch party" }).click();
  await page.getByLabel("Guest emails").fill(emails);
  await page.getByLabel("Start with").selectOption(contentId);
  const pending = page.waitForResponse(
    (r) =>
      r.url().endsWith("/api/v1/parties") && r.request().method() === "POST",
  );
  await page.getByRole("button", { name: "Create & send invitations" }).click();
  const response = await pending;
  expect(response.status()).toBe(201);
  const created = await response.json();
  await page.getByRole("link", { name: "Enter room" }).click();
  await expect(
    page.getByRole("heading", { name: "Host controls" }),
  ).toBeVisible();
  return created as { partyId: string; invitations: Array<{ url: string }> };
}
async function awaitReady(page: Page) {
  await expect(page.locator(".host-controls")).toContainText("READY", {
    timeout: 30000,
  });
  await expect
    .poll(() =>
      page.locator("video").evaluate((v: HTMLVideoElement) => v.readyState),
    )
    .toBeGreaterThanOrEqual(2);
}
async function guestJoin(
  browser: Browser,
  created: { partyId: string; invitations: Array<{ url: string }> },
  alias = "guestA",
  invitationIndex = 0,
) {
  const context = await browser.newContext({ baseURL: base });
  await loginShortcut(context, alias);
  const page = await context.newPage();
  await page.goto(new URL(created.invitations[invitationIndex].url, base).href);
  await page.getByRole("button", { name: "Open invitation" }).click();
  await expect(page.locator(".chat-panel")).toBeVisible();
  return { context, page };
}
async function startRoom(host: Page, guest: Page) {
  await awaitReady(host);
  await host.getByRole("button", { name: "Play for everyone" }).click();
  await expect
    .poll(
      () => host.locator("video").evaluate((v: HTMLVideoElement) => !v.paused),
      { timeout: 20000 },
    )
    .toBe(true);
  const start = await guest
    .locator("video")
    .evaluate((v: HTMLVideoElement) => v.currentTime);
  await expect
    .poll(
      () =>
        guest.locator("video").evaluate((v: HTMLVideoElement) => v.currentTime),
      { timeout: 20000 },
    )
    .toBeGreaterThan(start + 1);
}
test.describe("real watch party gateway + core + media", () => {
  test.skip(
    !key,
    "Set OPERATOR_KEY and start the complete local stack, including generated media and Mailpit.",
  );
  test("Mailpit delivers a real verified-email sign-in code", async ({
    page,
  }) => {
    const mailpit = await page.request
      .get(
        (process.env.MAILPIT_URL || "http://127.0.0.1:8025") +
          "/api/v1/messages",
        { timeout: 2000 },
      )
      .catch(() => null);
    test.skip(
      !mailpit?.ok(),
      "Mailpit is unavailable; actual queued email delivery requires the complete local stack.",
    );
    await emailSignIn(page, "host.a@example.test");
  });
  test.beforeEach(async ({ context }) => {
    await operator(context, "/scenario", {
      name: "clean-start",
      confirmReset: true,
    });
  });
  test("private invitation, actual synchronized video and durable chat", async ({
    browser,
    context,
    page,
  }) => {
    await loginShortcut(context, "hostA");
    const created = await createRoom(page);
    const guest = await guestJoin(browser, created);
    try {
      await startRoom(page, guest.page);
      const hostPosition = await page
        .locator("video")
        .evaluate((v: HTMLVideoElement) => v.currentTime);
      const guestPosition = await guest.page
        .locator("video")
        .evaluate((v: HTMLVideoElement) => v.currentTime);
      expect(Math.abs(hostPosition - guestPosition)).toBeLessThan(2);
      await guest.page.getByLabel("Chat message").fill("Together in sync");
      await guest.page.getByRole("button", { name: "Send message" }).click();
      await expect(
        page.getByText("Together in sync", { exact: true }),
      ).toBeVisible();
      await guest.page.getByRole("button", { name: "React 🔥" }).click();
      await page.getByRole("button", { name: "Pause room" }).click();
      await expect
        .poll(() =>
          guest.page
            .locator("video")
            .evaluate((v: HTMLVideoElement) => v.paused),
        )
        .toBe(true);
    } finally {
      await guest.context.close();
    }
  });
  test("healthy same-sequence authority supports Premium and sponsored viewers for 60 seconds", async ({
    browser,
    context,
    page,
  }) => {
    test.setTimeout(100000);
    await loginShortcut(context, "hostA");
    const created = await createRoom(
      page,
      "guest.a@example.test, premium.guest@example.test",
    );
    const sponsored = await guestJoin(browser, created);
    const premium = await guestJoin(browser, created, "premiumGuest", 1);
    const accepted = { host: 0, sponsored: 0, premium: 0 };
    let rejectedIntervals = 0;
    for (const [name, target] of [
      ["host", page],
      ["sponsored", sponsored.page],
      ["premium", premium.page],
    ] as const)
      target.on("response", (response) => {
        if (response.url().includes("/intervals") && response.status() >= 400)
          rejectedIntervals++;
        if (response.url().includes("/intervals") && response.status() === 200)
          accepted[name]++;
        if (response.url().includes("/api/v1/") && response.status() >= 400)
          void response
            .json()
            .then((body) =>
              console.log(
                JSON.stringify({
                  viewer: name,
                  status: response.status(),
                  path: new URL(response.url()).pathname,
                  error: body.error?.code,
                  message: body.error?.message,
                }),
              ),
            )
            .catch(() => {});
      });
    try {
      await startRoom(page, sponsored.page);
      await expect
        .poll(
          () =>
            premium.page
              .locator("video")
              .evaluate((v: HTMLVideoElement) => v.currentTime),
          { timeout: 15000 },
        )
        .toBeGreaterThan(1);
      await premium.page
        .getByRole("button", { name: "Show sync diagnostics" })
        .click();
      const version = Number(
        await premium.page.getByTestId("authority-version").textContent(),
      );
      const position = await premium.page
        .locator("video")
        .evaluate((v: HTMLVideoElement) => v.currentTime);
      await expect
        .poll(
          () =>
            premium.page
              .locator("video")
              .evaluate((v: HTMLVideoElement) => v.currentTime),
          { timeout: 65000, intervals: [500, 1000] },
        )
        .toBeGreaterThan(position + 60);
      expect(
        Number(
          await premium.page.getByTestId("authority-version").textContent(),
        ),
      ).toBeGreaterThan(version + 20);
      for (const [name, target] of [
        ["host", page],
        ["sponsored", sponsored.page],
        ["premium", premium.page],
      ] as const) {
        const state = await target
          .locator("video")
          .evaluate((v: HTMLVideoElement) => ({
            paused: v.paused,
            position: v.currentTime,
            ready: v.readyState,
          }));
        const gate = await target.locator(".player-shell").textContent();
        console.log(
          JSON.stringify({
            viewer: name,
            ...state,
            gate,
            accepted: accepted[name],
          }),
        );
        expect(state.paused, `${name}: ${gate}`).toBe(false);
      }
      expect(accepted.host).toBeGreaterThan(10);
      expect(accepted.sponsored).toBeGreaterThan(10);
      expect(accepted.premium).toBeGreaterThan(10);
      const hostQuota = await (
        await context.request.get("/api/v1/quota")
      ).json();
      const premiumQuota = await (
        await premium.context.request.get("/api/v1/quota")
      ).json();
      const sponsoredQuota = await (
        await sponsored.context.request.get("/api/v1/quota")
      ).json();
      expect(hostQuota.consumedMs).toBe(0);
      expect(premiumQuota.consumedMs).toBe(0);
      expect(sponsoredQuota.consumedMs).toBeGreaterThan(45000);
      expect(sponsoredQuota.confirmedMs).toBeGreaterThan(50000);
      expect(rejectedIntervals).toBe(0);
    } finally {
      await sponsored.context.close();
      await premium.context.close();
    }
  });
  test("live viewers follow the common program timestamp through a DVR seek", async ({
    browser,
    context,
    page,
  }) => {
    test.setTimeout(60000);
    await loginShortcut(context, "hostA");
    const created = await createRoom(
      page,
      "guest.a@example.test",
      "sample-live-1",
    );
    const guest = await guestJoin(browser, created);
    try {
      await startRoom(page, guest.page);
      await page.getByRole("button", { name: "Show sync diagnostics" }).click();
      await expect(page.getByTestId("program-anchor")).not.toHaveText("none");
      const anchor = Date.parse(
        (await page.getByTestId("program-anchor").textContent())!,
      );
      expect(Number.isFinite(anchor)).toBe(true);
      const hostPosition = await page
        .locator("video")
        .evaluate((v: HTMLVideoElement) => v.currentTime);
      const target = Math.max(0, Math.floor(hostPosition - 10));
      await page
        .getByRole("spinbutton", { name: "Seek seconds" })
        .fill(String(target));
      await page
        .getByRole("button", { name: "Seek seconds", exact: true })
        .click();
      await expect
        .poll(
          () =>
            page
              .locator("video")
              .evaluate((v: HTMLVideoElement) => v.currentTime),
          { timeout: 15000 },
        )
        .toBeLessThan(hostPosition - 3);
      const resume = page.getByRole("button", { name: "Play for everyone" });
      // Seeking buffers asynchronously; wait for its committed shared pause before readiness.
      await expect(resume).toBeVisible({timeout:15000});
      await awaitReady(page);
      await resume.click();
      await expect
        .poll(
          async () =>
            Math.abs(
              (await page
                .locator("video")
                .evaluate((v: HTMLVideoElement) => Date.parse(v.dataset.playheadProgramTime || "") / 1000)) -
                (await guest.page
                  .locator("video")
                  .evaluate((v: HTMLVideoElement) => Date.parse(v.dataset.playheadProgramTime || "") / 1000)),
            ),
          { timeout: 15000 },
        )
        .toBeLessThan(2);
      await expect
        .poll(
          () =>
            guest.page
              .locator("video")
              .evaluate((v: HTMLVideoElement) => !v.paused),
          { timeout: 10000 },
        )
        .toBe(true);
    } finally {
      await guest.context.close();
    }
  });
  test("host seeks to 100 seconds while paused and resumes everyone from that anchor", async ({
    browser,
    context,
    page,
  }) => {
    test.setTimeout(45000);
    await loginShortcut(context, "hostA");
    const created = await createRoom(page);
    await awaitReady(page);
    await page.getByRole("spinbutton", { name: "Seek seconds" }).fill("100");
    await page
      .getByRole("button", { name: "Seek seconds", exact: true })
      .click();
    await expect
      .poll(
        () =>
          page
            .locator("video")
            .evaluate((v: HTMLVideoElement) => v.currentTime),
        { timeout: 12000 },
      )
      .toBeGreaterThan(99);
    expect(
      await page.locator("video").evaluate((v: HTMLVideoElement) => v.paused),
    ).toBe(true);
    await page.reload();
    await awaitReady(page);
    await expect
      .poll(() =>
        page.locator("video").evaluate((v: HTMLVideoElement) => v.currentTime),
      )
      .toBeGreaterThan(99);
    const guest = await guestJoin(browser, created);
    try {
      await startRoom(page, guest.page);
      expect(
        await guest.page
          .locator("video")
          .evaluate((v: HTMLVideoElement) => v.currentTime),
      ).toBeGreaterThan(100);
    } finally {
      await guest.context.close();
    }
  });
  test("operator local sign-in is explicitly labeled as an email bypass", async ({
    page,
  }) => {
    await page.goto("/operator");
    await page.getByLabel("Local operator key").fill(key!);
    await page
      .getByRole("button", { name: "Unlock operator dashboard" })
      .click();
    await page.getByLabel("Synthetic account alias").fill("hostA");
    await expect(
      page.getByText("Local shortcut · bypasses email verification"),
    ).toBeVisible();
    await page
      .getByRole("button", { name: "Sign in as alias", exact: true })
      .click();
    await expect(page.getByRole("button", { name: "Sign out" })).toBeVisible();
    await page.getByRole("link", { name: "Discover", exact: true }).click();
    await expect(
      page.getByRole("button", { name: "Create a watch party" }),
    ).toBeVisible();
  });
  test("second device requires explicit transfer and fences old host", async ({
    browser,
    context,
    page,
  }) => {
    await loginShortcut(context, "hostA");
    const created = await createRoom(page);
    await awaitReady(page);
    const second = await browser.newContext({
      baseURL: base,
      storageState: await context.storageState(),
    });
    try {
      const other = await second.newPage();
      await other.goto("/party/" + created.partyId);
      await expect(
        other.getByRole("button", { name: "Transfer to this device" }),
      ).toBeVisible();
      await other
        .getByRole("button", { name: "Transfer to this device" })
        .click();
      await expect(
        other.getByRole("heading", { name: "Host controls" }),
      ).toBeVisible();
      await expect
        .poll(() =>
          page.locator("video").evaluate((v: HTMLVideoElement) => v.paused),
        )
        .toBe(true);
      await expect(page.getByRole("alert")).toContainText(/device|stale/i, {
        timeout: 10000,
      });
      await other
        .getByRole("button", { name: "Show sync diagnostics" })
        .click();
      await expect(other.getByTestId("sync-diagnostics")).toContainText("2/");
    } finally {
      await second.close();
    }
  });
  test("lost host renewals stop a guest at the last authority deadline", async ({
    browser,
    context,
    page,
  }) => {
    await loginShortcut(context, "hostA");
    const created = await createRoom(page);
    const guest = await guestJoin(browser, created);
    try {
      await startRoom(page, guest.page);
      await guest.page
        .getByRole("button", { name: "Show sync diagnostics" })
        .click();
      const started = Date.now();
      await operator(context, "/faults", {
        name: "host.transport.drop",
        enabled: true,
        partyId: created.partyId,
      });
      await expect
        .poll(
          () =>
            guest.page
              .locator("video")
              .evaluate((v: HTMLVideoElement) => v.paused),
          { timeout: 6500, intervals: [100, 100, 200] },
        )
        .toBe(true);
      expect(Date.now() - started).toBeLessThan(6500);
      const atPause = await guest.page
        .locator("video")
        .evaluate((v: HTMLVideoElement) => v.currentTime);
      await guest.page.waitForTimeout(1000);
      expect(
        await guest.page
          .locator("video")
          .evaluate((v: HTMLVideoElement) => v.currentTime),
      ).toBeLessThan(atPause + 0.25);
      await expect(guest.page.locator(".chat-panel")).toBeVisible();
    } finally {
      await operator(context, "/faults", {
        name: "host.transport.drop",
        enabled: false,
        partyId: created.partyId,
      });
      await guest.context.close();
    }
  });
});
test("signed-out private invitation hides private room metadata and token history", async ({
  page,
}) => {
  await page.goto("/invite/opaque-invalid-token-used-only-by-this-test");
  await expect(page).toHaveURL(/\/invite$/);
  await expect(
    page.getByRole("heading", { name: "A seat with your circle" }),
  ).toBeVisible();
  await expect(
    page.getByRole("link", { name: "Verify your email" }),
  ).toBeVisible();
  await expect(page.locator(".chat-panel")).toHaveCount(0);
});



