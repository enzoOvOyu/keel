import { lazy, Suspense, useLayoutEffect, useRef } from "react";
import { Skeleton } from "@keel/ui/components/skeleton";
import type { EditorProps, DiffEditorProps } from "@monaco-editor/react";
let ready: Promise<typeof import("@monaco-editor/react")> | undefined;
function localMonaco() {
  return (ready ||= Promise.all([
    import("@monaco-editor/react"),
    import("monaco-editor"),
    import("monaco-editor/editor/editor.worker.js?worker"),
  ]).then(([module, monaco, { default: Worker }]) => {
    self.MonacoEnvironment = {
      getWorker: (_, language) =>
        language === "json"
          ? import("monaco-editor/language/json/json.worker.js?worker").then(
              ({ default: JSONWorker }) => new JSONWorker(),
            )
          : new Worker(),
    };
    module.loader.config({ monaco });
    return module;
  }));
}
const Editor = lazy(() => localMonaco().then((m) => ({ default: m.default })));
const Diff = lazy(() => localMonaco().then((m) => ({ default: m.DiffEditor })));
export function CodeEditor(props: EditorProps & { onSave?: () => void }) {
  const save = useRef(props.onSave);
  save.current = props.onSave;
  return (
    <Suspense fallback={<Skeleton className="h-full min-h-40" />}>
      <Editor
        height="100%"
        theme="vs"
        {...props}
        onMount={(editor, monaco) => {
          if (props.onSave)
            editor.addCommand(monaco.KeyMod.CtrlCmd | monaco.KeyCode.KeyS, () =>
              save.current?.(),
            );
          props.onMount?.(editor, monaco);
        }}
        options={{
          minimap: { enabled: false },
          fontSize: 13,
          lineHeight: 22,
          scrollBeyondLastLine: false,
          automaticLayout: true,
          tabSize: 2,
          padding: { top: 16 },
          ...props.options,
        }}
      />
    </Suspense>
  );
}
export function CodeDiff(props: DiffEditorProps) {
  const editor = useRef<
    import("monaco-editor").editor.IStandaloneDiffEditor | null
  >(null);
  useLayoutEffect(
    () => () => {
      // Detach the paired models before the React wrapper disposes them.
      editor.current?.setModel(null);
      editor.current = null;
    },
    [],
  );
  return (
    <Suspense fallback={<Skeleton className="h-80" />}>
      <Diff
        height="100%"
        theme="vs"
        {...props}
        onMount={(instance, monaco) => {
          editor.current = instance;
          props.onMount?.(instance, monaco);
        }}
        options={{
          readOnly: true,
          renderSideBySide: true,
          automaticLayout: true,
          minimap: { enabled: false },
          fontSize: 13,
          ...props.options,
        }}
      />
    </Suspense>
  );
}
