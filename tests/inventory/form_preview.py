"""Map a restricted WordPress form snapshot for review only."""

import re


class UnsupportedForm(ValueError):
    pass


def contact_fields(template):
    if not isinstance(template, str):
        raise UnsupportedForm("missing template")
    fields = []
    keys = set()
    for index, part in enumerate(re.split(r"(\[[^\[\]]*\])", template)):
        if index % 2 == 0:
            if "[" in part or "]" in part:
                raise UnsupportedForm("invalid tag")
            continue
        if re.fullmatch(r'\[submit(?:\s+"[^"]*")?\]', part):
            continue
        tag = re.fullmatch(r"\[(text|textarea|email)(\*?)\s+([a-zA-Z][\w-]*)\]", part)
        if not tag or tag[3] in keys:
            raise UnsupportedForm("unsupported or duplicate tag")
        keys.add(tag[3])
        fields.append({"key": tag[3], "kind": tag[1], "required": bool(tag[2])})
    return fields


def step_condition(logic, first_step):
    match logic:
        case {"actionType": "show", "logicType": "all", "rules": [rule]} if len(logic) == 3:
            match rule:
                case {"fieldId": source, "operator": "is", "value": str(value)} if len(rule) == 3:
                    if str(source) in first_step and value:
                        return {"key": str(source), "equals": value}
    raise UnsupportedForm("unsupported step condition")


def gravity_fields(definitions):
    if not isinstance(definitions, list):
        raise UnsupportedForm("missing fields")
    fields = []
    keys = set()
    first_step = set()
    on_first_step = True
    for field in definitions:
        if not isinstance(field, dict) or set(field) - {"id", "type", "isRequired", "label", "conditionalLogic"}:
            raise UnsupportedForm("unsupported field options")
        number = field.get("id")
        key = str(number)
        if type(number) is not int or number <= 0 or key in keys:
            raise UnsupportedForm("invalid field ID")
        keys.add(key)
        kind = field.get("type")
        required = field.get("isRequired", False)
        logic = field.get("conditionalLogic", False)
        if not isinstance(required, bool):
            raise UnsupportedForm("invalid required flag")
        if kind == "page" and not required and first_step and fields[-1]["kind"] != "step":
            on_first_step = False
            fields.append({"key": key, "kind": "step", "show_if": step_condition(logic, first_step)})
        elif kind in ("text", "textarea", "email") and logic is False:
            if on_first_step:
                first_step.add(key)
            fields.append({"key": key, "kind": kind, "required": required})
        else:
            raise UnsupportedForm("unsupported control or branch")
    if fields and fields[-1]["kind"] == "step":
        raise UnsupportedForm("empty step")
    return fields


def form_previews(forms, issues):
    if forms is None:
        return None
    previews = []
    for form in forms:
        number = form.get("id") if isinstance(form, dict) else None
        if type(number) is not int or number <= 0:
            issues.append({"code": "UNSUPPORTED_FORM", "form_id": None, "reason": "invalid form ID"})
            continue
        try:
            tag = re.fullmatch(r'\[(contact-form-7|gravityform)\s+id="(\d+)"(?:\s+title="[^"\[\]]*")?\]', str(form.get("shortcode")))
            if not tag or tag[2] != str(number):
                raise UnsupportedForm("unsupported shortcode or ID mismatch")
            if tag[1] == "contact-form-7" and set(form) <= {"id", "shortcode", "form", "mail", "mail_2"}:
                fields = contact_fields(form.get("form"))
            elif tag[1] == "gravityform" and set(form) <= {"id", "shortcode", "fields", "notifications"}:
                fields = gravity_fields(form.get("fields"))
            else:
                raise UnsupportedForm("unsupported form settings")
            if not fields:
                raise UnsupportedForm("no controls")
            previews.append({"plugin": tag[1], "form_id": number, "mode": "preview",
                             "review_delivery": True, "fields": fields})
        except UnsupportedForm as error:
            issues.append({"code": "UNSUPPORTED_FORM", "form_id": number, "reason": str(error)})
    return previews
