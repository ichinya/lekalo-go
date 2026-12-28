use serde_json::{json, Value};
use std::io::Write;
use std::process::{Command, Stdio};

fn invoke(operation: &str, input: Value) -> std::process::Output {
    let mut child = Command::new(env!("CARGO_BIN_EXE_lekalo-go-check"))
        .stdin(Stdio::piped())
        .stdout(Stdio::piped())
        .spawn()
        .unwrap();
    let mut stdin = child.stdin.take().unwrap();
    let wire = json!({
        "protocol": "lekalo/runtime/v1", "request_id": "test-request",
        "operation": operation, "input": input
    });
    stdin
        .write_all(&serde_json::to_vec(&wire).unwrap())
        .unwrap();
    drop(stdin);
    child.wait_with_output().unwrap()
}

fn request(operation: &str, input: Value) -> Value {
    let output = invoke(operation, input);
    assert!(output.status.success());
    let response: Value = serde_json::from_slice(&output.stdout).unwrap();
    assert_eq!(response["protocol"], "lekalo/runtime/v1");
    assert_eq!(response["request_id"], "test-request");
    response["result"].clone()
}

#[test]
fn advertises_the_package_syntax_capabilities() {
    let info = request("describe", json!({}));
    let package: Value =
        serde_json::from_str(include_str!("../../../lekalo.package.json")).unwrap();
    assert_eq!(info["version"], package["version"]);
    assert_eq!(package["command"], json!([env!("CARGO_PKG_NAME")]));
    let mut keys: Vec<&str> = info
        .as_object()
        .unwrap()
        .keys()
        .map(String::as_str)
        .collect();
    keys.sort();
    assert_eq!(
        keys,
        vec![
            "binding_apis",
            "capabilities",
            "id",
            "operations",
            "rules_api",
            "version"
        ]
    );
    assert_eq!(info["id"], "lekalo-go");
    assert_eq!(
        info["capabilities"],
        json!(["source.declarations/v1", "source.matches/v1"])
    );
    assert_eq!(info["operations"], json!(["check", "target.version"]));
    assert_eq!(info["rules_api"], json!(["lekalo/contract-rules/v1"]));
    assert_eq!(info["binding_apis"], json!(["lekalo-go.queries/v1"]));
}

#[test]
fn evaluates_go_target_versions() {
    for version in ["1.18", "1.21", "1.22", "1.23", "1.24", "1.26", "1.26.9"] {
        assert_eq!(
            request("target.version", json!({"version":version})),
            json!({"version":version,"supported":true})
        );
    }
    for version in ["1.10", "1.17.9", "2.0", "1", "go1.22"] {
        assert_eq!(
            request("target.version", json!({"version":version})),
            json!({"version":version,"supported":false})
        );
    }
    for bad_input in [
        json!({}),
        json!({ "version": "" }),
        json!({ "version": 2021 }),
        json!({ "version": "2024", "extra": true }),
    ] {
        let output = invoke("target.version", bad_input);
        assert_eq!(output.status.code(), Some(2));
        assert!(output.stdout.is_empty());
    }
}

#[test]
fn uses_the_shared_declaration_fixture() {
    let fixture: Value =
        serde_json::from_str(include_str!("../../../test/portable-contract.json")).unwrap();
    let run = |content: &Value| {
        request(
            "check",
            json!({
                "files": [{"path": fixture["path"], "content": content}],
                "rules": [{"id": "fixture", "rules": fixture["rules"]}]
            }),
        )
    };
    assert_eq!(
        run(&fixture["valid"]),
        json!({"state":"complete","facts":{"fixture":{"public-declaration":{"declarations":[
            {"path":"service.go","kind":"function","name":"Health"}
        ]}}}})
    );
    assert_eq!(
        run(&fixture["invalid"])["facts"]["fixture"]["public-declaration"]["declarations"],
        json!([])
    );
}

#[test]
fn captures_from_selected_go_files_and_reports_incomplete_evidence() {
    let query = r#"((type_spec name: (type_identifier) @boundary) (#eq? @boundary "Response"))"#;
    let run = |content: &str, query: &str| {
        request(
            "check",
            json!({
                "files": [
                    {"path": "notes.md", "content": "ignored"},
                    {"path": "model.go", "content": content}
                ],
                "rules": [{"id":"wire","rules":{
                    "requires": ["source.matches/v1"],
                    "bindings": {"lekalo-go.queries/v1": {"response": query}},
                    "checks": [{"id":"response"}]
                }}]
            }),
        )
    };
    assert_eq!(
        run(
            "package api\ntype Response struct {}\ntype Other struct {}\n",
            query
        ),
        json!({"state":"complete","facts":{"wire":{"response":{"matches":[
            {"path":"model.go","kind":"boundary","name":"Response"}
        ]}}}})
    );
    let partial = json!({"state":"partial","facts":{}});
    assert_eq!(run("package api\ntype Response struct {", query), partial);
    assert_eq!(
        run("package api\ntype Response struct {}\n", "(not_a_go_node)"),
        partial
    );
}

#[test]
fn grammar_uses_the_supported_go_range_and_query_binding() {
    let grammar: Value =
        serde_json::from_str(include_str!("../../../runtime/grammar.json")).unwrap();
    assert_eq!(
        grammar["target_versions"],
        json!({"min":"1.18","max":"1.26"})
    );
    assert_eq!(grammar["binding_apis"], json!(["lekalo-go.queries/v1"]));
}
