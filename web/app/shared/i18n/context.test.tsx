import { render, screen } from "@testing-library/react";
import { describe, expect, it } from "vitest";

import { I18nProvider, useI18n } from "./context";

function Probe({ translationKey }: { translationKey: "nav.subscriptions" | "messages.deleted" }) {
  const { locale, t } = useI18n();
  return (
    <div>
      <p data-testid="locale">{locale}</p>
      <p data-testid="message">{translationKey === "messages.deleted" ? t(translationKey, { label: "sample.yaml" }) : t(translationKey)}</p>
    </div>
  );
}

describe("I18nProvider", () => {
  it("uses the browser language in automatic mode", () => {
    render(
      <I18nProvider>
        <Probe translationKey="nav.subscriptions" />
      </I18nProvider>,
    );

    expect(screen.getByTestId("locale")).toHaveTextContent("zh-CN");
    expect(document.documentElement).toHaveAttribute("lang", "zh-CN");
  });

  it("renders English translations and interpolates params", () => {
    localStorage.setItem("sandrone.locale", "en-US");

    render(
      <I18nProvider>
        <Probe translationKey="messages.deleted" />
      </I18nProvider>,
    );

    expect(screen.getByTestId("locale")).toHaveTextContent("en-US");
    expect(screen.getByTestId("message")).toHaveTextContent("sample.yaml");
    expect(document.documentElement).toHaveAttribute("lang", "en-US");
  });
});
