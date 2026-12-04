import type { Meta, StoryObj } from "@storybook/react-vite";
import { FakePushBrowser, PUSH_SUBSCRIPTION } from "../phone/pushTesting";
import { optionsWorld } from "./storyFixtures";
import { PhoneSection } from "./PhoneSection";

const meta = {
  title: "Options/PhoneSection",
  render: (_args, { loaded }) => <PhoneSection pushWindow={new FakePushBrowser()} now={loaded.world.now} />,
} satisfies Meta;
export default meta;
type Story = StoryObj<typeof meta>;

const ON = { on: true, address: "laptop.tail1234.ts.net", login: "me@example.com" };

export const TailnetOff: Story = {
  ...optionsWorld(async (_s, w) => w.setTailnet({ on: false, reason: "no Serve config proxies HTTPS to this port" })),
};

export const TailnetOnWithQRCode: Story = {
  ...optionsWorld(async (_s, w) => w.setTailnet(ON)),
};

export const PushOnForAnotherDevice: Story = {
  ...optionsWorld(async (_s, w) => {
    w.setTailnet(ON);
    await w.api.setPushSubscription({ subscription: PUSH_SUBSCRIPTION, device: "Pixel" });
  }),
};

export const LastPushFailed: Story = {
  ...optionsWorld(async (_s, w) => {
    w.setTailnet(ON);
    await w.api.setPushSubscription({ subscription: PUSH_SUBSCRIPTION, device: "iPhone" });
    w.failPush(503, "Service Unavailable");
  }),
};

export const PushExpired: Story = {
  ...optionsWorld(async (_s, w) => {
    w.setTailnet(ON);
    await w.api.setPushSubscription({ subscription: PUSH_SUBSCRIPTION, device: "iPhone" });
    w.failPush(410, "Gone");
  }),
};
