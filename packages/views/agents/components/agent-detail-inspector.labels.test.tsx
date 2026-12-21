import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { cleanup, fireEvent, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import type { Agent } from "@multica/core/types";
import { renderWithI18n } from "../../test/i18n";
import { signInForTest, signOutForTest } from "../../test/session";
import { AgentDetailInspector } from "./agent-detail-inspector";

vi.mock("@tanstack/react-query", async (importOriginal) => ({
  ...(await importOriginal<typeof import("@tanstack/react-query")>()),
  useQuery: () => ({ data: undefined, isSuccess: false }),
}));

// The picker is the only way agent labels ever reached the agent settings
// form. Mocking it means the assertion below fails loudly if the row is
// re-added, instead of passing because a real picker rendered nothing.
vi.mock("../../issues/components/pickers/label-picker", () => ({
  LabelPicker: () => <div data-testid="label-picker" />,
}));

vi.mock("../../common/avatar-upload-control", () => ({
  AvatarUploadControl: () => <div data-testid="avatar-upload" />,
}));

vi.mock("./inspector/model-picker", () => ({
  ModelPicker: () => <div data-testid="model-picker" />,
}));

vi.mock("./inspector/runtime-picker", () => ({
  RuntimePicker: () => <div data-testid="runtime-picker" />,
}));

vi.mock("./inspector/thinking-prop-row", () => ({
  ThinkingSettingField: () => <div data-testid="thinking-field" />,
}));

vi.mock("./inspector/service-tier-setting-field", () => ({
  ServiceTierSettingField: () => <div data-testid="service-tier-field" />,
}));

const agent = {
  id: "agent-1",
  workspace_id: "workspace-1",
  name: "Lambda",
  description: "Test agent",
  runtime_id: "runtime-1",
} as Agent;

describe("AgentDetailInspector labels", () => {
  beforeEach(() => { signInForTest(); });
  afterEach(() => {
    cleanup();
    signOutForTest();
  });

  // Agent labels were removed from the product (MUL-5600). Label Settings no
  // longer manages an agent catalog, so an attach-only picker here would be a
  // dead end pointing at a catalog the user cannot populate.
  it("does not offer a label picker", () => {
    renderWithI18n(
      <AgentDetailInspector
        agent={agent}
        runtime={null}
        runtimes={[]}
        members={[]}
        currentUserId="user-1"
        canEdit
        onUpdate={vi.fn(async () => {})}
      />,
    );

    // Sanity check: the profile card actually rendered.
    expect(screen.getByLabelText("Name")).toBeInTheDocument();

    expect(screen.queryByTestId("label-picker")).toBeNull();
    expect(screen.queryByText("Labels")).toBeNull();
  });

  it("waits for an explicit profile decision and can discard the draft", async () => {
    const onUpdate = vi.fn(async () => {});
    const user = userEvent.setup();
    renderWithI18n(
      <AgentDetailInspector
        agent={agent}
        runtime={null}
        runtimes={[]}
        members={[]}
        currentUserId="user-1"
        canEdit
        onUpdate={onUpdate}
      />,
    );

    const description = screen.getByLabelText("Description");
    await user.clear(description);
    await user.type(description, "Temporary profile");
    await user.tab();
    expect(onUpdate).not.toHaveBeenCalled();
    expect(screen.getByRole("button", { name: "Discard changes" })).toBeVisible();

    await user.click(screen.getByRole("button", { name: "Discard changes" }));
    expect(description).toHaveValue("Test agent");
    expect(onUpdate).not.toHaveBeenCalled();

    await user.clear(description);
    await user.type(description, "Saved profile");
    await user.click(screen.getByRole("button", { name: "Save changes" }));
    expect(onUpdate).toHaveBeenCalledWith(agent.id, {
      description: "Saved profile",
    });
  });

  it("keeps an explicit profile draft across a server cache update", () => {
    const onUpdate = vi.fn(async () => {});
    const props = {
      runtime: null,
      runtimes: [],
      members: [],
      currentUserId: "user-1",
      canEdit: true,
      onUpdate,
    };
    const { rerender } = renderWithI18n(
      <AgentDetailInspector {...props} agent={agent} />,
    );
    fireEvent.change(screen.getByLabelText("Description"), {
      target: { value: "Unsaved profile" },
    });
    rerender(
      <AgentDetailInspector
        {...props}
        agent={{ ...agent, description: "Changed on another client" }}
      />,
    );
    expect(screen.getByLabelText("Description")).toHaveValue("Unsaved profile");
    expect(onUpdate).not.toHaveBeenCalled();
  });

  it("retains a rejected profile save for an explicit retry", async () => {
    const onUpdate = vi.fn(async () => { throw new Error("Save failed"); });
    renderWithI18n(
      <AgentDetailInspector
        agent={agent}
        runtime={null}
        runtimes={[]}
        members={[]}
        currentUserId="user-1"
        canEdit
        onUpdate={onUpdate}
      />,
    );
    fireEvent.change(screen.getByLabelText("Description"), {
      target: { value: "Keep this draft" },
    });
    fireEvent.click(screen.getByRole("button", { name: "Save changes" }));
    await waitFor(() =>
      expect(screen.getByRole("button", { name: "Save changes" })).toBeEnabled(),
    );
    expect(screen.getByLabelText("Description")).toHaveValue("Keep this draft");
    expect(onUpdate).toHaveBeenCalledTimes(1);
    fireEvent.click(screen.getByRole("button", { name: "Discard changes" }));
    expect(screen.getByLabelText("Description")).toHaveValue("Test agent");
  });
});
