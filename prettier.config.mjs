// @ts-check

/**
 * The Prettier options go-jsfmt plans to support, each set to its default value.
 *
 * Source: `prettier.getSupportInfo()` from Prettier 3.10.2 (deprecated options omitted).
 * Left out as unsupported: embeddedLanguageFormatting, parser, plugins, filepath,
 * proseWrap, and every option that only affects JSX, Vue, HTML or CSS.
 * Options are grouped by the category Prettier gives them.
 * Prettier's experimental options are listed without the `experimental` prefix:
 * ternaries (experimentalTernaries) and operatorPosition (experimentalOperatorPosition).
 *
 * @see https://prettier.io/docs/options
 * @type {import("prettier").Config}
 */
const config = {
	// ─── Global ──────────────────────────────────────────────────────────────

	/** Line length Prettier tries to wrap at. int >= 0 */
	printWidth: 80,

	/** Number of spaces per indentation level. int >= 0 */
	tabWidth: 2,

	/** Indent with tabs instead of spaces. */
	useTabs: false,

	/** Line ending to emit. "lf" | "crlf" | "cr" | "auto" */
	endOfLine: "lf",

	// ─── Common (apply to several languages) ─────────────────────────────────

	/** Single quotes instead of double quotes. */
	singleQuote: false,

	/** Spaces inside object literal braces: `{ foo }` vs `{foo}`. */
	bracketSpacing: true,

	/** How to wrap object literals. "preserve" | "collapse" */
	objectWrap: "preserve",

	// ─── JavaScript ──────────────────────────────────────────────────────────

	/** Print semicolons at the end of statements. */
	semi: true,

	/** Parens around a sole arrow function parameter. "always" | "avoid" */
	arrowParens: "always",

	/** Trailing commas in multi-line constructs. "all" | "es5" | "none" */
	trailingComma: "all",

	/** When to quote object property names. "as-needed" | "consistent" | "preserve" */
	quoteProps: "as-needed",

	/**
	 * How ternaries are laid out when they don't fit on one line.
	 * Prettier name: experimentalTernaries (added in 3.1). Applies to `a ? b : c` and
	 * to TypeScript conditional types (`T extends U ? X : Y`).
	 * A ternary that fits on one line is printed the same either way: `a ? b : c`.
	 *
	 * false (default), "indented ternaries":
	 *   `?` and `:` start the branch lines. The condition stays on the line with `=`
	 *   when it fits. Each ternary chained in the else branch is indented one more level.
	 *
	 *     const animal = isBird
	 *       ? "bird"
	 *       : isCat
	 *         ? "cat"
	 *         : "fish";
	 *
	 * true, "curious ternaries":
	 *   `?` ends the condition line ("if"), `:` starts the else line ("else"), and
	 *   `: cond ?` means "else if". The whole ternary moves to a new line after `=` (or
	 *   `(`, or `return`), and chains stay flat, one case per line, like a switch.
	 *
	 *     const animal =
	 *       isBird ? "bird"
	 *       : isCat ? "cat"
	 *       : "fish";
	 *
	 *   When a branch doesn't fit after its condition, the condition line ends with `?`
	 *   and the branch goes on the next line, indented one level:
	 *
	 *     const el =
	 *       isLoading ?
	 *         showSpinnerForTheUserWhileLoading()
	 *       : renderTheActualContentHere(data);
	 *
	 *   With useTabs, a tab follows `:` so the else branch lines up with the then branch:
	 *   `:\t() => 2`.
	 */
	ternaries: false,

	/**
	 * Where a binary operator goes when a binary expression is broken across lines.
	 * Prettier name: experimentalOperatorPosition (added in 3.5). "start" | "end"
	 * Applies to arithmetic, comparison, `&&`, `||`, `??`, `instanceof`, `in` and the
	 * rest. It changes only which line the operator is on. Where lines break,
	 * indentation and the parentheses added around mixed `&&`/`||` stay the same.
	 *
	 * "end" (default): the operator ends the line before the break.
	 *
	 *     if (
	 *       (someCondition && anotherCondition) ||
	 *       (yetAnotherVeryLongConditionName && finalConditionHere)
	 *     ) {
	 *
	 * "start": the operator starts the line after the break.
	 *
	 *     if (
	 *       (someCondition && anotherCondition)
	 *       || (yetAnotherVeryLongConditionName && finalConditionHere)
	 *     ) {
	 */
	operatorPosition: "end",

	// ─── Special (pragmas, ranges, editor integration) ───────────────────────

	/**
	 * Only format files whose first block comment contains @format.
	 * (Prettier also accepts @prettier; go-jsfmt does not.)
	 */
	requirePragma: false,

	/** Insert an @format pragma into the file's first docblock. */
	insertPragma: false,

	/**
	 * Skip files whose first block comment contains @noformat.
	 * (Prettier also accepts @noprettier; go-jsfmt does not.)
	 */
	checkIgnorePragma: false,

	/** Start of the range to format (character offset). int >= 0 */
	rangeStart: 0,

	/** End of the range to format (exclusive character offset). Default is Infinity. */
	rangeEnd: Infinity,

	/**
	 * Cursor position to track through formatting (API: formatWithCursor; CLI prints it to stderr).
	 * -1 means no cursor. Rarely set in a config file.
	 */
	cursorOffset: -1,

	// ─── Config-file only ────────────────────────────────────────────────────

	/**
	 * Per-glob overrides. Each entry has `files` (glob or array of globs), an optional
	 * `excludeFiles`, and `options` (any of the options above). Empty by default.
	 *
	 * Example:
	 *   { files: ["*.test.js"], excludeFiles: ["legacy.test.js"], options: { printWidth: 120 } }
	 */
	overrides: [],
};

export default config;
