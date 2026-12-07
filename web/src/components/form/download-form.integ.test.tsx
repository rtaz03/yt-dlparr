import "fake-indexeddb/auto";
import userEvent, { type UserEvent } from "@testing-library/user-event";
import {
  afterEach,
  beforeAll,
  beforeEach,
  describe,
  expect,
  it,
  vi,
} from "vitest";
import {
  type CreateJobRequest,
  type Job,
  NetworkError,
  ProblemError,
} from "@/api/client.ts";
import { Toaster } from "@/components/ui/sonner";
import { TooltipProvider } from "@/components/ui/tooltip";
import { activate } from "@/i18n/i18n.ts";
import { loadCookies, removeCookies, saveCookies } from "@/lib/cookies.ts";
import type { SaveFolders } from "@/lib/options.ts";
import { cookieEntry as entry, job as fakeJob } from "@/test-fakes.ts";
import {
  act,
  fireEvent,
  render,
  screen,
  waitFor,
  within,
} from "@/test-render.tsx";
import { DownloadForm } from "./download-form.tsx";

const jobs = vi.hoisted(() => ({
  submit: vi.fn<(r: CreateJobRequest) => Promise<Job>>(),
  signInRequest: 0,
}));

vi.mock("@/lib/jobs-context.tsx", () => ({
  useJobActions: () => ({
    submit: jobs.submit,
    signInRequest: jobs.signInRequest,
    cancel: vi.fn(),
    remove: vi.fn(),
    retry: vi.fn(),
    clearHistory: vi.fn(),
  }),
}));

const bothFolders: SaveFolders = {
  video: "/media/video",
  audio: "/media/music",
};
const noFolders: SaveFolders = { video: null, audio: null };

const job = fakeJob({ kind: "video", options: {} });

const cookieText = [
  "# Netscape HTTP Cookie File",
  entry(".youtube.com", "SID"),
  entry(".youtube.com", "HSID"),
  entry(".google.com", "SSID"),
  "",
].join("\n");

const notHTTPError = "Enter a full http:// or https:// URL.";
const playlistError =
  "Playlists and channels aren't supported yet. Paste a single video's URL.";
const langsError =
  "Use all, or up to 10 comma-separated language codes such as en or pt-BR.";

function problem(fields?: Record<string, string>, status = 400) {
  return new ProblemError(status, {
    type: "about:blank",
    title: "Bad Request",
    status,
    detail: "Some fields are invalid.",
    fields,
  });
}

beforeAll(async () => {
  await import("@/lib/request-schema.ts");
});

beforeEach(() => {
  jobs.signInRequest = 0;
  jobs.submit.mockReset();
  jobs.submit.mockResolvedValue(job);
});

afterEach(async () => {
  await removeCookies();
});

async function renderForm(saveFolders: SaveFolders | null = bothFolders) {
  const user = userEvent.setup();
  const view = render(
    <TooltipProvider>
      <DownloadForm saveFolders={saveFolders ?? undefined} />
      <Toaster />
    </TooltipProvider>,
  );
  await act(async () => {});
  return { user, ...view };
}

function urlInput() {
  return screen.getByLabelText("Video URL");
}

async function download(
  user: UserEvent,
  url = "https://example.com/watch?v=1",
) {
  await user.clear(urlInput());
  if (url !== "") await user.type(urlInput(), url);
  await user.click(screen.getByRole("button", { name: "Download" }));
}

function lastRequest(): CreateJobRequest {
  const call = jobs.submit.mock.calls.at(-1);
  if (!call) throw new Error("nothing was submitted");
  return call[0];
}

async function pick(user: UserEvent, select: string, option: string) {
  await user.click(screen.getByRole("combobox", { name: select }));
  await user.click(await screen.findByRole("option", { name: option }));
}

async function openAdvanced(user: UserEvent) {
  await user.click(screen.getByRole("button", { name: "Advanced options" }));
}

async function openTab(user: UserEvent, name: RegExp) {
  await user.click(screen.getByRole("tab", { name }));
}

function expectFieldError(el: HTMLElement, message: string) {
  expect(el).toHaveAttribute("aria-invalid", "true");
  expect(el).toHaveAccessibleDescription(expect.stringContaining(message));
}

describe("download form", () => {
  it("has a visible Video URL label tied to the input", async () => {
    await renderForm();
    expect(urlInput().tagName).toBe("INPUT");
    expect(screen.getByText("Video URL")).toBeVisible();
  });

  it("submits a default video job with every option", async () => {
    const { user } = await renderForm();
    await download(user);
    expect(lastRequest()).toEqual({
      url: "https://example.com/watch?v=1",
      options: {
        audioOnly: false,
        videoQuality: "best",
        videoContainer: "mp4",
        audioFormat: "mp3",
        embedThumbnail: true,
        embedMetadata: true,
        embedChapters: true,
        subtitles: false,
        sponsorblockMode: "off",
        sponsorblockCategories: ["sponsor", "selfpromo"],
        useCookies: false,
        saveToServer: true,
        downloadToBrowser: true,
      },
    });
  });

  it("clears the URL after the job is created", async () => {
    const { user } = await renderForm();
    await download(user);
    expect(urlInput()).toHaveValue("");
  });

  it("sends the chosen video quality and format", async () => {
    const { user } = await renderForm();
    await pick(user, "Quality", "1080p");
    await pick(user, "Format", "MKV");
    await download(user);
    expect(lastRequest().options).toMatchObject({
      videoQuality: "1080",
      videoContainer: "mkv",
    });
  });

  it("hints at MKV above 1080p in MP4", async () => {
    const { user } = await renderForm();
    const hint = /Choose MKV for the best stream/;
    expect(screen.queryByText(hint)).not.toBeInTheDocument();
    await pick(user, "Quality", "2160p");
    expect(screen.getByText(hint)).toBeVisible();
    await pick(user, "Format", "MKV");
    expect(screen.queryByText(hint)).not.toBeInTheDocument();
  });

  it("switches to audio formats for Audio only", async () => {
    const { user } = await renderForm();
    await user.click(screen.getByRole("radio", { name: "Audio only" }));
    expect(screen.getByRole("radio", { name: "Audio only" })).toHaveAttribute(
      "aria-checked",
      "true",
    );
    await pick(user, "Format", "M4A");
    await pick(user, "Audio quality", "Quality 2");
    await download(user);
    expect(lastRequest().options).toMatchObject({
      audioOnly: true,
      audioFormat: "m4a",
      audioQuality: 2,
    });
  });

  it("disables audio quality with a reason for formats it doesn't apply to", async () => {
    const { user } = await renderForm();
    await user.click(screen.getByRole("radio", { name: "Audio only" }));
    await pick(user, "Audio quality", "Quality 0 (best)");
    await pick(user, "Format", "Opus");
    const select = screen.getByRole("combobox", { name: "Audio quality" });
    expect(select).toBeDisabled();
    expect(select).toHaveAccessibleDescription(
      "Audio quality applies only to MP3 and M4A.",
    );
    await download(user);
    expect(lastRequest().options).not.toHaveProperty("audioQuality");
  });

  it("shows both delivery switches when the kind has a save folder", async () => {
    const { user } = await renderForm();
    const save = screen.getByRole("switch", { name: "Save to server" });
    expect(save).toBeChecked();
    expect(
      screen.getByRole("switch", { name: "Download to browser" }),
    ).toBeChecked();
    await user.click(screen.getByText("Save to server"));
    expect(save).not.toBeChecked();
    await download(user);
    expect(lastRequest().options).toMatchObject({
      saveToServer: false,
      downloadToBrowser: true,
    });
  });

  it("hides the delivery switches without a save folder for the kind", async () => {
    const { user } = await renderForm({ video: "/media/video", audio: null });
    expect(
      screen.getByRole("switch", { name: "Save to server" }),
    ).toBeVisible();
    await user.click(screen.getByRole("radio", { name: "Audio only" }));
    expect(
      screen.queryByRole("switch", { name: "Save to server" }),
    ).not.toBeInTheDocument();
    expect(
      screen.queryByRole("switch", { name: "Download to browser" }),
    ).not.toBeInTheDocument();
    await download(user);
    expect(lastRequest().options).toMatchObject({
      saveToServer: false,
      downloadToBrowser: true,
    });
  });

  it("shows the server's delivery error under the switches", async () => {
    const { user } = await renderForm();
    jobs.submit.mockRejectedValueOnce(
      problem({
        downloadToBrowser: "Turn on Save to server or Download to browser.",
      }),
    );
    await user.click(screen.getByText("Save to server"));
    await user.click(screen.getByText("Download to browser"));
    await download(user);
    expect(
      screen.getByRole("switch", { name: "Download to browser" }),
    ).toHaveAccessibleDescription(
      "Turn on Save to server or Download to browser.",
    );
  });
});

describe("Advanced options", () => {
  it("starts collapsed and opens on the toggle", async () => {
    const { user } = await renderForm();
    const toggle = screen.getByRole("button", { name: "Advanced options" });
    expect(toggle).toHaveAttribute("aria-expanded", "false");
    expect(screen.queryByRole("tablist")).not.toBeInTheDocument();
    await openAdvanced(user);
    expect(toggle).toHaveAttribute("aria-expanded", "true");
    const tabs = within(screen.getByRole("tablist")).getAllByRole("tab");
    expect(tabs.map((t) => t.textContent)).toEqual([
      "Subtitles",
      "Embed",
      "SponsorBlock",
      "Sign-in",
    ]);
  });

  it("hides Subtitles for audio-only jobs", async () => {
    const { user } = await renderForm();
    await openAdvanced(user);
    await user.keyboard("{Escape}");
    await user.click(screen.getByRole("radio", { name: "Audio only" }));
    await openAdvanced(user);
    expect(screen.queryByRole("tab", { name: /Subtitles/ })).toBeNull();
    expect(screen.getByRole("tab", { name: /Embed/ })).toHaveAttribute(
      "aria-selected",
      "true",
    );
  });

  it("embeds subtitles in the chosen languages", async () => {
    const { user } = await renderForm();
    await openAdvanced(user);
    await openTab(user, /Subtitles/);
    await user.click(screen.getByRole("switch", { name: /Embed subtitles/ }));
    const langs = screen.getByRole("textbox", { name: "Languages" });
    await user.clear(langs);
    await user.type(langs, "en,pt-BR");
    expect(screen.getByRole("tab", { name: /Subtitles/ })).toHaveTextContent(
      "On",
    );
    await download(user);
    expect(lastRequest().options).toMatchObject({
      subtitles: true,
      subtitleLangs: "en,pt-BR",
    });
  });

  it("refuses bad languages before making a request", async () => {
    const { user } = await renderForm();
    await openAdvanced(user);
    await openTab(user, /Subtitles/);
    await user.click(screen.getByRole("switch", { name: /Embed subtitles/ }));
    const langs = screen.getByRole("textbox", { name: "Languages" });
    await user.clear(langs);
    await user.type(langs, "English");
    await openTab(user, /Embed/);
    await download(user);
    expect(jobs.submit).not.toHaveBeenCalled();
    const shown = screen.getByRole("textbox", { name: "Languages" });
    expectFieldError(shown, langsError);
    expect(document.activeElement).toBe(shown);
  });

  it("opens Advanced on the tab of a server field error", async () => {
    const { user } = await renderForm();
    await openAdvanced(user);
    await openTab(user, /SponsorBlock/);
    await user.click(screen.getByRole("radio", { name: "Cut out" }));
    await openTab(user, /Embed/);
    await openAdvanced(user);
    expect(screen.queryByRole("tablist")).toBeNull();
    jobs.submit.mockRejectedValueOnce(
      problem({ sponsorblockCategories: "Pick at least one category." }),
    );
    await download(user);
    expect(screen.getByRole("tab", { name: /SponsorBlock/ })).toHaveAttribute(
      "aria-selected",
      "true",
    );
    expect(
      screen.getByRole("group", { name: "Segments" }),
    ).toHaveAccessibleDescription("Pick at least one category.");
  });

  it.each([
    ["WAV", true, "WAV files can't hold a thumbnail."],
    ["WebM", false, "WebM files can't hold a thumbnail."],
  ])(
    "disables the thumbnail with a reason for %s",
    async (format, audio, reason) => {
      const { user } = await renderForm();
      if (audio)
        await user.click(screen.getByRole("radio", { name: "Audio only" }));
      await pick(user, "Format", format);
      await openAdvanced(user);
      await openTab(user, /Embed/);
      const thumb = screen.getByRole("switch", { name: /Thumbnail/ });
      expect(thumb).toBeDisabled();
      expect(thumb).not.toBeChecked();
      expect(thumb).toHaveAccessibleDescription(
        expect.stringMatching(new RegExp(`^${reason}`)),
      );
      await download(user);
      expect(lastRequest().options?.embedThumbnail).toBe(false);
    },
  );

  it("turns embedding off per item and notes the tab", async () => {
    const { user } = await renderForm();
    await openAdvanced(user);
    await openTab(user, /Embed/);
    await user.click(screen.getByRole("switch", { name: /Chapters/ }));
    await user.click(screen.getByRole("switch", { name: /Metadata/ }));
    expect(screen.getByRole("tab", { name: /Embed/ })).toHaveTextContent(
      "Changed",
    );
    await download(user);
    expect(lastRequest().options).toMatchObject({
      embedThumbnail: true,
      embedMetadata: false,
      embedChapters: false,
    });
  });

  it("cuts or marks the chosen SponsorBlock segments", async () => {
    const { user } = await renderForm();
    await openAdvanced(user);
    await openTab(user, /SponsorBlock/);
    expect(screen.getByRole("radio", { name: "Off" })).toHaveAttribute(
      "aria-checked",
      "true",
    );
    expect(screen.getByText(/downloaded as is/)).toBeVisible();
    expect(screen.queryByRole("group", { name: "Segments" })).toBeNull();

    await user.click(screen.getByRole("radio", { name: "Cut out" }));
    expect(screen.getByText(/Removes the chosen segments/)).toHaveTextContent(
      "The video ID is sent to the SponsorBlock API.",
    );
    expect(screen.getByRole("tab", { name: /SponsorBlock/ })).toHaveTextContent(
      "Cut",
    );
    const segments = screen.getByRole("group", { name: "Segments" });
    const sponsor = within(segments).getByRole("button", { name: "Sponsor" });
    expect(sponsor).toHaveAttribute("aria-pressed", "true");
    await user.click(within(segments).getByRole("button", { name: "Intro" }));
    await user.click(sponsor);
    await download(user);
    expect(lastRequest().options).toMatchObject({
      sponsorblockMode: "cut",
      sponsorblockCategories: ["selfpromo", "intro"],
    });

    await openAdvanced(user);
    await user.click(screen.getByRole("radio", { name: "Mark as chapters" }));
    expect(
      screen.getByText(/Turns the chosen segments into chapters/),
    ).toHaveTextContent("The video ID is sent to the SponsorBlock API.");
    expect(screen.getByRole("tab", { name: /SponsorBlock/ })).toHaveTextContent(
      "Mark",
    );
    await download(user);
    expect(lastRequest().options?.sponsorblockMode).toBe("mark");
  });

  it("offers every SponsorBlock category with a tooltip", async () => {
    const { user } = await renderForm();
    await openAdvanced(user);
    await openTab(user, /SponsorBlock/);
    await user.click(screen.getByRole("radio", { name: "Cut out" }));
    const chips = within(
      screen.getByRole("group", { name: "Segments" }),
    ).getAllByRole("button");
    expect(chips).toHaveLength(9);
    await user.hover(
      within(screen.getByRole("group", { name: "Segments" })).getByRole(
        "button",
        { name: "Sponsor" },
      ),
    );
    expect(await screen.findByRole("tooltip")).toHaveTextContent(
      /Paid promotions/,
    );
  });
});

function setPhone(phone: boolean) {
  vi.stubGlobal(
    "matchMedia",
    vi.fn((query: string) => ({
      matches: !phone,
      media: query,
      addEventListener: () => {},
      removeEventListener: () => {},
    })),
  );
}

function setScreen(width: number, height: number) {
  const size = { width, height };
  const listeners = new Set<() => void>();
  const holds = (query: string) =>
    query.split(" and ").every((part) => {
      const m = /\((min-width|min-height): (\d+)px\)/.exec(part);
      if (!m) throw new Error(`unexpected media query ${query}`);
      return (m[1] === "min-width" ? size.width : size.height) >= Number(m[2]);
    });
  vi.stubGlobal(
    "matchMedia",
    vi.fn((query: string) => ({
      get matches() {
        return holds(query);
      },
      media: query,
      addEventListener: (_: string, fn: () => void) => listeners.add(fn),
      removeEventListener: (_: string, fn: () => void) => listeners.delete(fn),
    })),
  );
  return {
    resize(w: number, h: number) {
      size.width = w;
      size.height = h;
      for (const fn of listeners) fn();
    },
  };
}

function advancedButton() {
  return screen.getByRole("button", { name: "Advanced options" });
}

function advancedDialog() {
  return screen.getByRole("dialog", { name: "Advanced options" });
}

describe.each([
  ["a popover on wide screens", false],
  ["a bottom sheet on phones", true],
])("Advanced options as %s", (_, phone) => {
  beforeEach(() => setPhone(phone));
  afterEach(() => {
    vi.unstubAllGlobals();
  });

  it("opens as a dialog, moves focus into it and sets aria-expanded", async () => {
    const { user } = await renderForm();
    expect(screen.queryByRole("dialog")).toBeNull();
    const button = advancedButton();
    await user.click(button);
    expect(button).toHaveAttribute("aria-expanded", "true");
    const dialog = advancedDialog();
    expect(dialog).toContainElement(document.activeElement as HTMLElement);
    expect(dialog).toHaveAttribute(
      "data-advanced",
      phone ? "sheet" : "popover",
    );
  });

  it("closes on Escape and returns focus to the button", async () => {
    const { user } = await renderForm();
    await openAdvanced(user);
    await user.keyboard("{Escape}");
    expect(screen.queryByRole("dialog")).toBeNull();
    expect(advancedButton()).toHaveAttribute("aria-expanded", "false");
    expect(document.activeElement).toBe(advancedButton());
  });

  it("keeps its values once closed and submits them", async () => {
    const { user } = await renderForm();
    await openAdvanced(user);
    await openTab(user, /Embed/);
    await user.click(screen.getByRole("switch", { name: /Metadata/ }));
    await user.keyboard("{Escape}");
    expect(screen.queryByRole("dialog")).toBeNull();
    await download(user);
    expect(lastRequest().options?.embedMetadata).toBe(false);
    await openAdvanced(user);
    expect(screen.getByRole("tab", { name: /Embed/ })).toHaveAttribute(
      "aria-selected",
      "true",
    );
    expect(screen.getByRole("switch", { name: /Metadata/ })).not.toBeChecked();
  });

  it("reopens on submit and focuses the first invalid field", async () => {
    const { user } = await renderForm();
    await openAdvanced(user);
    await openTab(user, /Subtitles/);
    await user.click(screen.getByRole("switch", { name: /Embed subtitles/ }));
    const langs = screen.getByRole("textbox", { name: "Languages" });
    await user.clear(langs);
    await user.type(langs, "English");
    await openTab(user, /Embed/);
    await user.keyboard("{Escape}");
    expect(screen.queryByRole("dialog")).toBeNull();
    await user.type(urlInput(), "https://example.com/watch?v=1");
    await user.keyboard("{Enter}");
    expect(jobs.submit).not.toHaveBeenCalled();
    const shown = within(advancedDialog()).getByRole("textbox", {
      name: "Languages",
    });
    expectFieldError(shown, langsError);
    expect(document.activeElement).toBe(shown);
  });

  it("reopens on a server error and focuses the invalid group", async () => {
    const { user } = await renderForm();
    await openAdvanced(user);
    await openTab(user, /SponsorBlock/);
    await user.click(screen.getByRole("radio", { name: "Cut out" }));
    await user.keyboard("{Escape}");
    jobs.submit.mockRejectedValueOnce(
      problem({ sponsorblockCategories: "Pick at least one category." }),
    );
    await download(user);
    const segments = within(advancedDialog()).getByRole("group", {
      name: "Segments",
    });
    expect(segments).toContainElement(document.activeElement as HTMLElement);
  });
});

describe("Advanced options by screen size", () => {
  afterEach(() => {
    vi.unstubAllGlobals();
  });

  it.each([
    [1280, 900, "popover"],
    [390, 844, "sheet"],
    [844, 390, "sheet"],
  ])("open at %d×%d as a %s", async (width, height, kind) => {
    setScreen(width, height);
    const { user } = await renderForm();
    await openAdvanced(user);
    expect(advancedDialog()).toHaveAttribute("data-advanced", kind);
  });
});

describe("Advanced options on rotation", () => {
  afterEach(() => {
    vi.unstubAllGlobals();
  });

  it("switches from the popover to the Sheet when the screen turns short", async () => {
    const screenSize = setScreen(1280, 900);
    const { user } = await renderForm();
    await openAdvanced(user);
    expect(advancedDialog()).toHaveAttribute("data-advanced", "popover");
    await user.keyboard("{Escape}");
    act(() => screenSize.resize(844, 390));
    await openAdvanced(user);
    expect(advancedDialog()).toHaveAttribute("data-advanced", "sheet");
  });
});

describe("Advanced options popover focus order", () => {
  beforeEach(() => setPhone(false));
  afterEach(() => {
    vi.unstubAllGlobals();
  });

  async function renderWithNext() {
    const user = userEvent.setup();
    render(
      <TooltipProvider>
        <DownloadForm saveFolders={bothFolders} />
        <button type="button">Next on the page</button>
      </TooltipProvider>,
    );
    await act(async () => {});
    await openAdvanced(user);
    return user;
  }

  it("goes back to its button on Shift+Tab from its first control", async () => {
    const user = await renderWithNext();
    const first = screen.getByRole("tab", { name: /Subtitles/ });
    expect(first).toHaveFocus();
    await user.tab({ shift: true });
    expect(advancedButton()).toHaveFocus();
    expect(advancedDialog()).toBeInTheDocument();
    await user.tab();
    expect(first).toHaveFocus();
  });

  it("moves on to what follows its button on Tab from its last control", async () => {
    const user = await renderWithNext();
    const langs = screen.getByRole("textbox", { name: "Languages" });
    langs.focus();
    await user.tab();
    expect(
      screen.getByRole("button", { name: "Next on the page" }),
    ).toHaveFocus();
    expect(screen.queryByRole("dialog")).toBeNull();
  });

  it("wraps to the page's first control when nothing follows it", async () => {
    const user = userEvent.setup();
    render(
      <TooltipProvider>
        <button type="button">First on the page</button>
        <DownloadForm saveFolders={bothFolders} />
      </TooltipProvider>,
    );
    await act(async () => {});
    await openAdvanced(user);
    screen.getByRole("textbox", { name: "Languages" }).focus();
    await user.tab();
    expect(
      screen.getByRole("button", { name: "First on the page" }),
    ).toHaveFocus();
    expect(screen.queryByRole("dialog")).toBeNull();
  });
});

describe("yt-dlp flags", () => {
  it("shows no flag names on any tab", async () => {
    const { user } = await renderForm();
    await openAdvanced(user);
    for (const tab of [/Subtitles/, /Embed/, /SponsorBlock/, /Sign-in/]) {
      await openTab(user, tab);
      if (tab.source === "SponsorBlock") {
        await user.click(screen.getByRole("radio", { name: "Cut out" }));
        expect(document.body.textContent).not.toMatch(/--[a-z]/);
        await user.click(
          screen.getByRole("radio", { name: "Mark as chapters" }),
        );
      }
      expect(document.body.textContent).not.toMatch(/--[a-z]/);
    }
    await user.click(screen.getByRole("radio", { name: "Audio only" }));
    expect(document.body.textContent).not.toMatch(/--[a-z]/);
  });

  it.each([
    [/Subtitles/, "Embed subtitles in the video", /writes them into the video/],
    [/Embed/, "Thumbnail", /cover art/],
    [/Embed/, "Metadata", /title, uploader/],
    [/Embed/, "Chapters", /chapter markers/],
    [/Sign-in/, "Use cookies", /signed in/],
  ])(
    "explains %s %s in a tooltip that opens on focus",
    async (tab, label, help) => {
      const { user } = await renderForm();
      await openAdvanced(user);
      await openTab(user, tab);
      const info = screen.getByRole("button", { name: `About ${label}` });
      act(() => info.focus());
      expect(await screen.findByRole("tooltip")).toHaveTextContent(help);
      expect(
        screen.getByRole("switch", { name: label }),
      ).toHaveAccessibleDescription(expect.stringMatching(help));
    },
  );

  it("opens a tooltip on a tap", async () => {
    const { user } = await renderForm();
    await openAdvanced(user);
    await openTab(user, /Embed/);
    await user.pointer({
      keys: "[TouchA]",
      target: screen.getByRole("button", { name: "About Thumbnail" }),
    });
    expect(await screen.findByRole("tooltip")).toHaveTextContent(/cover art/);
  });

  it("closes the tooltip on a second tap", async () => {
    const { user } = await renderForm();
    await openAdvanced(user);
    await openTab(user, /Embed/);
    const info = screen.getByRole("button", { name: "About Thumbnail" });
    await user.pointer({ keys: "[TouchA]", target: info });
    expect(await screen.findByRole("tooltip")).toBeInTheDocument();
    await user.pointer({ keys: "[TouchA]", target: info });
    expect(screen.queryByRole("tooltip")).toBeNull();
  });
});

describe("Sign-in", () => {
  async function openSignIn(user: UserEvent) {
    await openAdvanced(user);
    await openTab(user, /Sign-in/);
  }

  function savedCookiesSwitch() {
    return waitFor(() => {
      const use = screen.getByRole("switch", { name: /Use cookies/ });
      expect(use).toBeEnabled();
      return use;
    });
  }

  it("disables Use cookies with a reason until cookies are saved", async () => {
    const { user } = await renderForm();
    await openSignIn(user);
    const use = screen.getByRole("switch", { name: /Use cookies/ });
    expect(use).toBeDisabled();
    expect(use).toHaveAccessibleDescription(
      expect.stringMatching(/^Load a cookies\.txt first\./),
    );
    expect(
      screen.getByText(
        "With YouTube Premium cookies, choose MKV for the highest-bitrate streams.",
      ),
    ).toBeVisible();
  });

  it("loads pasted cookies, shows their summary, never their values", async () => {
    const { user } = await renderForm();
    await openSignIn(user);
    await user.click(screen.getByRole("button", { name: "Load cookies.txt" }));
    const dialog = screen.getByRole("dialog", { name: "Load cookies" });
    expect(dialog).toHaveTextContent(/private window/);
    expect(dialog).toHaveTextContent(/without signing out/);
    await user.click(within(dialog).getByLabelText("Or paste it here"));
    await user.paste(cookieText);
    await user.click(
      within(dialog).getByRole("button", { name: "Save cookies" }),
    );

    await waitFor(() =>
      expect(
        screen.queryByRole("dialog", { name: "Load cookies" }),
      ).not.toBeInTheDocument(),
    );
    const summary = screen.getByText(/3 cookies for/);
    expect(summary).toHaveTextContent("google.com and youtube.com");
    expect(document.body).not.toHaveTextContent("secret-value");
    const use = screen.getByRole("switch", { name: /Use cookies/ });
    expect(use).toBeEnabled();
    expect(use).toBeChecked();
    expect(screen.getByRole("tab", { name: /Sign-in/ })).toHaveTextContent(
      "On",
    );

    await download(user);
    expect(lastRequest()).toMatchObject({
      cookies: cookieText,
      options: { useCookies: true },
    });
  });

  it("loads cookies from a file", async () => {
    const { user } = await renderForm();
    await openSignIn(user);
    await user.click(screen.getByRole("button", { name: "Load cookies.txt" }));
    const file = new File([cookieText], "cookies.txt", { type: "text/plain" });
    await user.upload(screen.getByLabelText("Choose a file"), file);
    expect(await screen.findByText(/3 cookies for/)).toBeVisible();
  });

  it("opens Advanced on Sign-in when Retry asks for cookies", async () => {
    const { rerender } = await renderForm();
    expect(screen.queryByRole("tablist")).toBeNull();
    jobs.signInRequest = 1;
    rerender(
      <TooltipProvider>
        <DownloadForm saveFolders={bothFolders} />
      </TooltipProvider>,
    );
    expect(screen.getByRole("tab", { name: /Sign-in/ })).toHaveAttribute(
      "aria-selected",
      "true",
    );
  });

  it("refuses pasted text with no cookie entries", async () => {
    const { user } = await renderForm();
    await openSignIn(user);
    await user.click(screen.getByRole("button", { name: "Load cookies.txt" }));
    const paste = screen.getByLabelText("Or paste it here");
    await user.click(paste);
    await user.paste("# Netscape HTTP Cookie File\n");
    await user.click(screen.getByRole("button", { name: "Save cookies" }));
    expectFieldError(
      paste,
      "No cookies found. Export cookies.txt while signed in.",
    );
  });

  it("refuses a bad file without echoing it", async () => {
    const { user } = await renderForm();
    await openSignIn(user);
    await user.click(screen.getByRole("button", { name: "Load cookies.txt" }));
    const paste = screen.getByLabelText("Or paste it here");
    await user.click(paste);
    await user.paste("secret-value not a cookie");
    await user.click(screen.getByRole("button", { name: "Save cookies" }));
    expectFieldError(
      paste,
      "Line 1 isn't a cookies.txt entry. Export the file again in Netscape format.",
    );
    expect(screen.getByRole("dialog")).toBeInTheDocument();
  });

  it("announces a cookies error in the dialog", async () => {
    const { user } = await renderForm();
    await openSignIn(user);
    await user.click(screen.getByRole("button", { name: "Load cookies.txt" }));
    await user.click(screen.getByLabelText("Or paste it here"));
    await user.paste("# Netscape HTTP Cookie File\n");
    await user.click(screen.getByRole("button", { name: "Save cookies" }));
    expect(screen.getByRole("alert")).toHaveTextContent(
      "No cookies found. Export cookies.txt while signed in.",
    );
  });

  it("ties the server's cookies error to the cookies button", async () => {
    await saveCookies(cookieText);
    const { user } = await renderForm();
    await openSignIn(user);
    await user.click(await savedCookiesSwitch());
    jobs.submit.mockRejectedValueOnce(
      problem({ cookies: "The cookies aren't a valid cookies.txt." }),
    );
    await download(user);
    expect(
      screen.getByRole("button", { name: "Replace" }),
    ).toHaveAccessibleDescription("The cookies aren't a valid cookies.txt.");
  });

  it("uses saved cookies only when Use cookies is on", async () => {
    await saveCookies(cookieText);
    const { user } = await renderForm();
    await openSignIn(user);
    const use = await savedCookiesSwitch();
    expect(use).not.toBeChecked();
    await download(user);
    expect(lastRequest()).not.toHaveProperty("cookies");
    expect(lastRequest().options?.useCookies).toBe(false);

    await openAdvanced(user);
    await user.click(screen.getByRole("switch", { name: /Use cookies/ }));
    await download(user);
    expect(lastRequest().cookies).toBe(cookieText);
  });

  it("removes saved cookies and turns Use cookies off", async () => {
    await saveCookies(cookieText);
    const { user } = await renderForm();
    await openSignIn(user);
    await user.click(await savedCookiesSwitch());
    await user.click(screen.getByRole("button", { name: "Remove" }));
    const use = await waitFor(() => {
      const found = screen.getByRole("switch", { name: /Use cookies/ });
      expect(found).toBeDisabled();
      return found;
    });
    expect(use).not.toBeChecked();
    expect(screen.queryByText(/cookies for/)).not.toBeInTheDocument();
    await download(user);
    expect(lastRequest()).not.toHaveProperty("cookies");
  });

  it("brings removed cookies back from the toast's Undo", async () => {
    await saveCookies(cookieText);
    const { user } = await renderForm();
    await openSignIn(user);
    await user.click(await savedCookiesSwitch());
    await user.click(screen.getByRole("button", { name: "Remove" }));
    const toasts = await screen.findAllByText("Removed the saved cookies.");
    const newest = toasts[0]?.closest("[data-sonner-toast]");
    if (!(newest instanceof HTMLElement)) throw new Error("no toast");
    await user.click(within(newest).getByRole("button", { name: "Undo" }));
    expect(screen.queryByRole("dialog")).toBeNull();
    await openSignIn(user);
    await waitFor(() =>
      expect(screen.getByRole("switch", { name: /Use cookies/ })).toBeChecked(),
    );
    expect(await loadCookies()).toMatchObject({ text: cookieText });
    await download(user);
    expect(lastRequest().cookies).toBe(cookieText);
  });

  it("replaces saved cookies through the dialog", async () => {
    await saveCookies(cookieText);
    const { user } = await renderForm();
    await openSignIn(user);
    await user.click(await screen.findByRole("button", { name: "Replace" }));
    await user.click(screen.getByLabelText("Or paste it here"));
    await user.paste(`${entry(".vimeo.com", "a")}\n`);
    await user.click(screen.getByRole("button", { name: "Save cookies" }));
    expect(await screen.findByText(/1 cookie for vimeo\.com/)).toBeVisible();
  });
});

describe("submitting", () => {
  it.each([
    ["succeeds", true],
    ["fails", false],
  ])(
    "stays busy until the create request %s, refusing more submits",
    async (_, ok) => {
      let settle: () => void = () => {};
      jobs.submit.mockReturnValueOnce(
        new Promise<Job>((resolve, reject) => {
          settle = () => (ok ? resolve(job) : reject(problem({}, 429)));
        }),
      );
      const { user } = await renderForm();
      await user.type(urlInput(), "https://example.com/watch?v=1");
      const button = screen.getByRole("button", { name: "Download" });
      await user.click(button);

      expect(button).toHaveAttribute("aria-disabled", "true");
      expect(button).toHaveAttribute("aria-busy", "true");
      expect(button).toHaveAccessibleName("Download");
      await user.click(button);
      await user.click(urlInput());
      await user.keyboard("{Enter}");
      expect(jobs.submit).toHaveBeenCalledTimes(1);
      await act(async () => settle());
      expect(button).not.toHaveAttribute("aria-disabled");
      expect(button).not.toHaveAttribute("aria-busy");
    },
  );

  it("never marks the button busy for a submit it refuses locally", async () => {
    const { user } = await renderForm();
    const button = screen.getByRole("button", { name: "Download" });
    const busy: (string | null)[] = [];
    const watch = new MutationObserver(() =>
      busy.push(button.getAttribute("aria-busy")),
    );
    watch.observe(button, { attributeFilter: ["aria-busy"] });
    await download(user, "ftp://example.com/a.mp3");
    await act(async () => {});
    watch.disconnect();
    expectFieldError(urlInput(), notHTTPError);
    expect(busy).toEqual([]);
  });

  it("keeps focus on the button and marks it busy while the job is created", async () => {
    let resolve: (j: Job) => void = () => {};
    jobs.submit.mockReturnValueOnce(
      new Promise<Job>((r) => {
        resolve = r;
      }),
    );
    const { user } = await renderForm();
    await user.type(urlInput(), "https://example.com/watch?v=1");
    const button = screen.getByRole("button", { name: "Download" });
    await user.click(button);

    expect(document.activeElement).toBe(button);
    expect(button).not.toBeDisabled();
    expect(button).toHaveAttribute("aria-disabled", "true");
    await user.click(button);
    expect(jobs.submit).toHaveBeenCalledTimes(1);
    await act(async () => resolve(job));
    expect(button).not.toHaveAttribute("aria-disabled");
  });

  it.each([
    ["an ftp url", "ftp://example.com/a.mp3", notHTTPError],
    ["a url without a scheme", "www.youtube.com/watch?v=1", notHTTPError],
    ["an empty url", "", "Enter a video URL."],
    [
      "a url over 2048 characters",
      `https://example.com/${"a".repeat(2029)}`,
      "The URL is too long (at most 2048 bytes).",
    ],
  ])("refuses %s before making a request", async (_, url, message) => {
    const { user } = await renderForm();
    if (url.length > 100) {
      await user.click(urlInput());
      await user.paste(url);
      await user.click(screen.getByRole("button", { name: "Download" }));
    } else {
      await download(user, url);
    }
    expect(jobs.submit).not.toHaveBeenCalled();
    expectFieldError(urlInput(), message);
    expect(screen.getByRole("status")).toBeEmptyDOMElement();
    expect(document.activeElement).toBe(urlInput());
  });

  it("shows the form errors again in the language chosen afterwards", async () => {
    jobs.submit.mockRejectedValueOnce(
      new ProblemError(400, {
        type: "about:blank",
        title: "Bad Request",
        status: 400,
        detail: "The queue is full.",
        code: "queue_full",
        params: {},
        fieldMessages: {
          url: { code: "url_not_http", params: {}, detail: notHTTPError },
        },
      }),
    );
    const { user } = await renderForm();
    await download(user, "https://example.com/a");
    expectFieldError(urlInput(), notHTTPError);
    const input = urlInput();
    await act(async () => activate("ja"));
    try {
      expect(input).not.toHaveAccessibleDescription(notHTTPError);
      expect(screen.queryByText(notHTTPError)).not.toBeInTheDocument();
    } finally {
      await act(async () => activate("en"));
    }
    expectFieldError(urlInput(), notHTTPError);
  });

  it("shows the server's url error inline and focuses the input", async () => {
    jobs.submit.mockRejectedValueOnce(problem({ url: playlistError }));
    const { user } = await renderForm();
    await download(user, "https://www.youtube.com/playlist?list=PL0123456789");
    expectFieldError(urlInput(), playlistError);
    expect(document.activeElement).toBe(urlInput());
    expect(screen.getByRole("status")).toBeEmptyDOMElement();
  });

  it("renders a server url error the same way as a local one", async () => {
    const markup = (el: HTMLElement) =>
      el.innerHTML.replace(/_r_[0-9a-z]+_/g, "id");
    jobs.submit.mockRejectedValueOnce(problem({ url: notHTTPError }));
    const server = await renderForm();
    await download(server.user);
    expectFieldError(urlInput(), notHTTPError);
    await server.user.clear(urlInput());
    const serverHTML = markup(server.container);
    server.unmount();

    const local = await renderForm();
    await download(local.user, "ftp://example.com/a.mp3");
    await local.user.clear(urlInput());
    expect(markup(local.container)).toBe(serverHTML);
  });

  it("clears the field error on a later successful submit", async () => {
    jobs.submit.mockRejectedValueOnce(problem({ url: playlistError }));
    const { user } = await renderForm();
    await download(user, "https://www.youtube.com/playlist?list=PL0123456789");
    await download(user);
    expect(urlInput()).not.toHaveAttribute("aria-invalid");
    expect(screen.queryByText(playlistError)).not.toBeInTheDocument();
  });

  it("keeps the form-level message when a field isn't shown inline", async () => {
    jobs.submit.mockRejectedValueOnce(
      problem({ audioFormat: "Not supported." }),
    );
    const { user } = await renderForm();
    await download(user);
    expect(screen.getByRole("status")).toHaveTextContent(
      "Some fields are invalid.",
    );
  });

  it("says the server can't be reached when fetch fails", async () => {
    jobs.submit.mockRejectedValueOnce(new NetworkError());
    const { user } = await renderForm();
    await download(user);
    const status = screen.getByRole("status");
    expect(status).toHaveAttribute("aria-live", "polite");
    expect(status).toHaveTextContent(
      "Can't reach the server. Check it's running.",
    );
    expect(screen.getByText(/Can't reach the server/)).toHaveClass(
      "text-destructive",
    );
  });

  it("shows the message of other failures", async () => {
    jobs.submit.mockRejectedValueOnce(
      new ProblemError(429, {
        type: "about:blank",
        title: "Too Many Requests",
        status: 429,
        detail: "The queue is full.",
      }),
    );
    const { user } = await renderForm();
    await download(user);
    expect(screen.getByRole("status")).toHaveTextContent("The queue is full.");
  });

  it("leaves delivery to the server before /api/info answers", async () => {
    const { user } = await renderForm(null);
    expect(screen.queryByRole("switch", { name: "Save to server" })).toBeNull();
    await download(user);
    expect(lastRequest().options).not.toHaveProperty("saveToServer");
  });

  it("ignores a second submit that lands before the first re-renders", async () => {
    const { user } = await renderForm();
    await user.type(urlInput(), "https://example.com/watch?v=1");
    const form = urlInput().closest("form");
    if (!form) throw new Error("no form");
    await act(async () => {
      fireEvent.submit(form);
      fireEvent.submit(form);
    });
    expect(jobs.submit).toHaveBeenCalledTimes(1);
  });

  it("puts each of the server's field errors on its own field", async () => {
    const { user } = await renderForm();
    await openAdvanced(user);
    await openTab(user, /Subtitles/);
    await user.click(screen.getByRole("switch", { name: /Embed subtitles/ }));
    await openTab(user, /Embed/);
    await user.keyboard("{Escape}");
    jobs.submit.mockRejectedValueOnce(
      problem({
        subtitleLangs: langsError,
        saveToServer: "No save folder for video.",
      }),
    );
    await download(user);
    expectFieldError(
      screen.getByRole("textbox", { name: "Languages" }),
      langsError,
    );
    expect(
      screen.getByRole("switch", { name: "Save to server" }),
    ).toHaveAccessibleDescription("No save folder for video.");
    expect(urlInput()).not.toHaveAttribute("aria-invalid");
    expect(
      screen.getByRole("switch", { name: "Download to browser" }),
    ).not.toHaveAttribute("aria-invalid");
  });

  it("focuses the URL, the first invalid field, when later ones fail too", async () => {
    const { user } = await renderForm();
    await openAdvanced(user);
    await openTab(user, /Subtitles/);
    await user.click(screen.getByRole("switch", { name: /Embed subtitles/ }));
    const langs = screen.getByRole("textbox", { name: "Languages" });
    await user.clear(langs);
    await user.type(langs, "English");
    await user.keyboard("{Escape}");
    await download(user, "ftp://example.com/a.mp3");
    expect(jobs.submit).not.toHaveBeenCalled();
    expectFieldError(urlInput(), notHTTPError);
    expect(document.activeElement).toBe(urlInput());
  });

  it("hides the switches with no save folders at all", async () => {
    await renderForm(noFolders);
    expect(screen.queryByRole("switch")).toBeNull();
  });
});
