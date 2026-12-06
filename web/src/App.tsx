import { Button } from "@/components/ui/button";

export default function App() {
  return (
    <main className="mx-auto flex min-h-svh max-w-2xl flex-col items-center justify-center gap-6 p-6">
      <h1 className="text-3xl font-semibold tracking-tight">yt-dlparr</h1>
      <Button disabled>Download</Button>
    </main>
  );
}
